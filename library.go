package main

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/dhowden/tag"
	"github.com/egoist/mygo"
)

type Song struct {
	File      string `json:"file"`
	Stem      string `json:"stem"`
	Title     string `json:"title"`
	Artist    string `json:"artist"`
	Album     string `json:"album"`
	Directory string `json:"directory"`
	Size      int64  `json:"size"`
	Added     int64  `json:"added"`
	Cover     string `json:"cover"`
	Lyrics    bool   `json:"lyrics"`
	Hidden    bool   `json:"hidden"`
	Invalid   bool   `json:"invalid"`
}
type entry struct {
	info, coverInfo, lyricInfo fs.FileInfo
	path, cover, lyrics        string
	song                       Song
}

func (d *Desktop) Directory(remove string) ([]string, error) {
	var add string
	if remove == "" {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: d.main, Directory: true, Title: "添加音乐文件夹"})
		if err != nil || len(paths) == 0 {
			return nil, err
		}
		add = paths[0]
	}
	d.scanMu.Lock()
	defer d.scanMu.Unlock()
	s := d.service
	dirs := []string{}
	for _, dir := range append([]string{filepath.Join(s.folder, "songs")}, s.dirs...) {
		if add != "" && (dir == add || strings.HasPrefix(dir, add+string(filepath.Separator)) || strings.HasPrefix(add, dir+string(filepath.Separator))) {
			return nil, errors.New("该目录与现有曲库重叠")
		}
		if dir != remove && dir != filepath.Join(s.folder, "songs") {
			dirs = append(dirs, dir)
		}
	}
	if add != "" {
		dirs = append(dirs, add)
	}
	data, _ := json.Marshal(dirs)
	if err := d.Remember("dirs:"+s.folder, string(data)); err != nil {
		return nil, err
	}
	s.dirs = dirs
	return dirs, nil
}

// Directory mtimes detect additions, deletions and renames. In-place
// edits may leave them unchanged, so periodically recheck file metadata.
func (d *Desktop) LibraryChanged() bool {
	d.scanMu.Lock()
	defer d.scanMu.Unlock()
	s := d.service
	if time.Since(s.scanned) >= 2*time.Minute {
		return true
	}
	for dir, stamp := range s.stamps {
		info, err := os.Stat(dir)
		if os.IsNotExist(err) && stamp.IsZero() {
			continue
		}
		if err != nil || !info.ModTime().Equal(stamp) {
			return true
		}
	}
	return false
}
func (d *Desktop) Library() ([]Song, error) {
	d.scanMu.Lock()
	defer d.scanMu.Unlock()
	return d.scan(d.service)
}
func (d *Desktop) scan(s *service) ([]Song, error) {
	media := map[string]entry{}
	stamps := map[string]time.Time{}
	for _, sub := range []string{"lyrics", "covers"} {
		dir := filepath.Join(s.folder, sub)
		if info, err := os.Stat(dir); err == nil {
			stamps[dir] = info.ModTime()
		} else if os.IsNotExist(err) {
			stamps[dir] = time.Time{}
		} else {
			return nil, err
		}
	}
	songs := []Song{}
	tx, err := d.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	for i, root := range append([]string{filepath.Join(s.folder, "songs")}, s.dirs...) {
		stamps[root] = time.Time{}
		err = filepath.WalkDir(root, func(path string, de fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if strings.HasPrefix(de.Name(), ".") && path != root {
				if de.IsDir() {
					return fs.SkipDir
				}
				return nil
			}
			if de.IsDir() {
				info, err := de.Info()
				if err != nil {
					return err
				}
				stamps[path] = info.ModTime()
				return nil
			}
			if !de.Type().IsRegular() {
				return nil
			}
			ext := filepath.Ext(path)
			switch strings.ToLower(ext) {
			case ".mp3", ".flac", ".wav", ".ogg", ".oga", ".m4a", ".aac", ".opus", ".aiff":
			default:
				return nil
			}
			info, err := de.Info()
			if err != nil {
				return err
			}
			file := path
			if i == 0 {
				file, _ = filepath.Rel(root, path)
			}
			stem := strings.TrimSuffix(file, ext)
			var song Song
			var stamp int64
			var cached string
			var hidden bool
			err = tx.QueryRow("SELECT stamp,metadata,hidden FROM tracks WHERE path=?", path).Scan(&stamp, &cached, &hidden)
			if err != nil && !errors.Is(err, sql.ErrNoRows) {
				return err
			}
			if cached == "" || stamp != info.ModTime().UnixNano() || json.Unmarshal([]byte(cached), &song) != nil {
				title, artist, _ := strings.Cut(filepath.Base(stem), " - ")
				song = Song{Title: title, Artist: artist, Added: info.ModTime().UnixMilli(), Size: info.Size(), Invalid: info.Size() == 0}
				f, err := os.Open(path)
				if err != nil {
					song.Invalid = true
				} else {
					meta, readErr := tag.ReadFrom(f)
					f.Close()
					if readErr == nil {
						if meta.Title() != "" {
							song.Title = meta.Title()
						}
						if meta.Artist() != "" {
							song.Artist = meta.Artist()
						}
						song.Album = meta.Album()
						if meta.Picture() != nil {
							song.Cover = "embedded"
						}
						song.Lyrics = meta.Lyrics() != ""
					} else if strings.EqualFold(ext, ".mp3") || strings.EqualFold(ext, ".flac") {
						song.Invalid = !validHeader(path)
					}
				}
				data, _ := json.Marshal(song)
				_, err = tx.Exec("INSERT INTO tracks(path,stamp,metadata) VALUES(?,?,?) ON CONFLICT(path) DO UPDATE SET stamp=excluded.stamp,metadata=excluded.metadata", path, info.ModTime().UnixNano(), string(data))
				if err != nil {
					return err
				}
			}
			song.File = file
			song.Stem = stem
			song.Directory = filepath.Dir(path)
			song.Hidden = hidden
			base := strings.TrimSuffix(path, ext)
			coverBase, lyricBase := base, base
			if i == 0 {
				coverBase = filepath.Join(s.folder, "covers", stem)
				lyricBase = filepath.Join(s.folder, "lyrics", stem)
			}
			item := entry{info: info, path: path, lyrics: lyricBase + ".lrc"}
			for _, suffix := range []string{".jpg", ".png", ".jpeg", ".webp"} {
				if stat, e := os.Lstat(coverBase + suffix); e == nil && stat.Mode().IsRegular() {
					item.coverInfo = stat
					item.cover = coverBase + suffix
					break
				}
			}
			if item.cover != "" || song.Cover != "" {
				song.Cover = file
			}
			if stat, e := os.Lstat(item.lyrics); e == nil && stat.Mode().IsRegular() {
				item.lyricInfo = stat
				song.Lyrics = true
			} else {
				item.lyrics = ""
			}
			item.song = song
			media[file] = item
			songs = append(songs, song)
			return nil
		})
		if err != nil && !(i > 0 && os.IsNotExist(err)) {
			return nil, err
		}
	}
	if err = tx.Commit(); err != nil {
		return nil, err
	}
	d.mu.Lock()
	s.media = media
	s.stamps = stamps
	s.scanned = time.Now()
	d.mu.Unlock()
	sort.SliceStable(songs, func(i, j int) bool { return songs[i].Added > songs[j].Added })
	return songs, nil
}
func (d *Desktop) DeleteSong(file, directory string) error {
	d.scanMu.Lock()
	defer d.scanMu.Unlock()
	d.mu.Lock()
	defer d.mu.Unlock()
	s := d.service
	item, ok := s.media[file]
	if !ok || item.song.Directory != directory {
		return errors.New("曲库已变化，请重新选择歌曲")
	}
	info, err := os.Lstat(item.path)
	if err != nil || !info.Mode().IsRegular() || !os.SameFile(info, item.info) {
		return errors.New("歌曲文件已变化，请重新扫描曲库")
	}
	q := s.queue
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, job := range q.jobs {
		if job.Song.Stem == item.song.Stem && (job.State == "running" || job.State == "waiting" || job.State == "paused") {
			return errors.New("请先完成或取消该歌曲的下载任务")
		}
	}
	cover, lyrics := item.cover, item.lyrics
	for _, other := range s.media {
		if other.path == item.path {
			continue
		}
		if cover != "" && other.cover != "" && os.SameFile(other.coverInfo, item.coverInfo) {
			cover = ""
		}
		if lyrics != "" && other.lyrics != "" && os.SameFile(other.lyricInfo, item.lyricInfo) {
			lyrics = ""
		}
	}
	if p := d.audio.stream; p != nil {
		p.mu.Lock()
		current := p.head.name == file
		if p.next != nil && p.next.name == file {
			p.next.file.Close()
			p.next = nil
		}
		p.mu.Unlock()
		if current {
			d.audio.close()
		}
	}
	if d.audio.pending == file {
		d.audio.pending = ""
	}
	if err = os.Remove(item.path); err != nil {
		return err
	}
	delete(s.media, file)
	_, err = d.db.Exec("DELETE FROM tracks WHERE path=?", item.path)
	for path, original := range map[string]fs.FileInfo{cover: item.coverInfo, lyrics: item.lyricInfo} {
		if path == "" {
			continue
		}
		stat, e := os.Lstat(path)
		if os.IsNotExist(e) {
			continue
		}
		if e == nil {
			if !os.SameFile(original, stat) {
				e = fmt.Errorf("文件已变化，已保留 %s", path)
			} else {
				e = os.Remove(path)
			}
		}
		err = errors.Join(err, e)
	}
	if err != nil {
		return fmt.Errorf("音频已删除，部分资料清理失败：%w", err)
	}
	return nil
}

func (d *Desktop) Hide(file string, hide bool) error {
	d.scanMu.Lock()
	defer d.scanMu.Unlock()
	_, err := d.db.Exec("UPDATE tracks SET hidden=? WHERE path=?", hide, d.service.media[file].path)
	return err
}
func (d *Desktop) Edit(file, title, artist, album string) error {
	d.scanMu.Lock()
	defer d.scanMu.Unlock()
	item, ok := d.service.media[file]
	if !ok || strings.TrimSpace(title) == "" {
		return errors.New("歌曲或标题无效")
	}
	return writeTags(item.path, title, artist, album, nil, "")
}

var stampPattern = regexp.MustCompile(`\[(\d+):(\d{1,2})(?:[.:](\d+))?\]`)
var offsetPattern = regexp.MustCompile(`(?i)\[offset:([+-]?\d+)\]`)

func parseLyrics(text string) [][2]any {
	lines := [][2]any{}
	offset := 0
	if m := offsetPattern.FindStringSubmatch(text); m != nil {
		offset, _ = strconv.Atoi(m[1])
	}
	raw := strings.Split(strings.TrimPrefix(text, "\ufeff"), "\n")
	for _, line := range raw {
		words := strings.TrimSpace(stampPattern.ReplaceAllString(line, ""))
		if words == "" {
			continue
		}
		for _, m := range stampPattern.FindAllStringSubmatch(line, -1) {
			min, _ := strconv.Atoi(m[1])
			sec, _ := strconv.Atoi(m[2])
			ms, _ := strconv.Atoi((m[3] + "000")[:3])
			lines = append(lines, [2]any{words, max(0, min*60000+sec*1000+ms+offset)})
		}
	}
	if len(lines) == 0 {
		for _, line := range raw {
			if line = strings.TrimSpace(line); line != "" {
				lines = append(lines, [2]any{line, nil})
			}
		}
	} else {
		sort.SliceStable(lines, func(i, j int) bool { return lines[i][1].(int) < lines[j][1].(int) })
	}
	return lines
}
func (d *Desktop) handler(front http.Handler) http.Handler {
	mux := http.NewServeMux()
	mux.Handle("/", front)
	media := func(w http.ResponseWriter, r *http.Request) {
		d.mu.Lock()
		item, ok := d.service.media[r.URL.Query().Get("name")]
		d.mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		if r.URL.Path == "/songs" {
			http.ServeFile(w, r, item.path)
			return
		}
		if r.URL.Path == "/covers" && item.cover != "" {
			http.ServeFile(w, r, item.cover)
			return
		}
		if r.URL.Path == "/lyrics" {
			var text string
			if item.lyrics != "" {
				data, err := os.ReadFile(item.lyrics)
				if err != nil {
					http.Error(w, err.Error(), 500)
					return
				}
				text = string(data)
			} else if item.song.Lyrics {
				if m, err := readMetadata(item.path); err == nil {
					text = m.Lyrics()
				}
			}
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(parseLyrics(text))
			return
		}
		if m, err := readMetadata(item.path); err == nil && m.Picture() != nil {
			pic := m.Picture()
			http.ServeContent(w, r, fmt.Sprint("art.", pic.Ext), time.Time{}, bytes.NewReader(pic.Data))
			return
		}
		http.NotFound(w, r)
	}
	for _, route := range []string{"/songs", "/covers", "/lyrics"} {
		mux.HandleFunc(route, media)
	}
	return mux
}
func readMetadata(path string) (tag.Metadata, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return tag.ReadFrom(f)
}

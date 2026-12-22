package main

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/egoist/mygo"
)

// Compare only equal-size candidates. Scans replace the media map atomically.
func (d *Desktop) Copies() ([][]string, error) {
	d.mu.Lock()
	media := d.service.media
	d.mu.Unlock()
	sizes := map[int64][]entry{}
	for _, item := range media {
		if !item.song.Hidden && !item.song.Invalid {
			sizes[item.song.Size] = append(sizes[item.song.Size], item)
		}
	}
	groups := [][]string{}
	for _, items := range sizes {
		if len(items) < 2 {
			continue
		}
		matches := map[string][]string{}
		for _, item := range items {
			f, err := os.Open(item.path)
			if err != nil {
				return nil, err
			}
			hash := sha256.New()
			_, err = io.Copy(hash, f)
			f.Close()
			if err != nil {
				return nil, err
			}
			key := string(hash.Sum(nil))
			matches[key] = append(matches[key], item.song.File)
		}
		for _, files := range matches {
			if len(files) > 1 {
				sort.Strings(files)
				groups = append(groups, files)
			}
		}
	}
	sort.Slice(groups, func(i, j int) bool { return groups[i][0] < groups[j][0] })
	return groups, nil
}

func transferFilter(playlist bool) mygo.FileFilter {
	if playlist {
		return mygo.FileFilter{Name: "UTF-8 歌单", Extensions: []string{"m3u8", "m3u"}}
	}
	return mygo.FileFilter{Name: "声屿曲库记录", Extensions: []string{"json"}}
}

func (d *Desktop) ExportRecords(playlist bool, payload string) (bool, error) {
	filter := transferFilter(playlist)
	path, err := mygo.Dialog.Save(mygo.SaveDialogOptions{Parent: d.main, Title: "导出", DefaultPath: "声屿." + filter.Extensions[0], Filters: []mygo.FileFilter{filter}})
	if err != nil || path == "" {
		return false, err
	}
	ext := strings.ToLower(filepath.Ext(path))
	if ext != "."+filter.Extensions[0] && !(playlist && ext == ".m3u") {
		return false, errors.New("文件扩展名不正确")
	}
	if playlist {
		var files []string
		if err = json.Unmarshal([]byte(payload), &files); err != nil {
			return false, err
		}
		var text strings.Builder
		text.WriteString("#EXTM3U\n")
		d.mu.Lock()
		media := d.service.media
		d.mu.Unlock()
		for _, file := range files {
			item, ok := media[file]
			if !ok || strings.ContainsAny(item.path, "\r\n") {
				return false, errors.New("歌单含失效或无法导出的路径")
			}
			name := item.path
			if rel, e := filepath.Rel(filepath.Dir(path), name); e == nil {
				name = "." + string(filepath.Separator) + rel
			}
			text.WriteString(filepath.ToSlash(name) + "\n")
		}
		payload = text.String()
	}
	if err := replaceText(path, payload); err != nil {
		return false, err
	}
	return true, nil
}

func replaceText(path, payload string) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), ".shengyu-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, err = tmp.WriteString(payload)
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), path)
}

type Imported struct {
	Name    string   `json:"name"`
	Files   []string `json:"files"`
	Missing int      `json:"missing"`
	Backup  string   `json:"backup"`
}

func (d *Desktop) ImportRecords(playlist bool) (*Imported, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: d.main, Title: "导入", Filters: []mygo.FileFilter{transferFilter(playlist)}})
	if err != nil || len(paths) == 0 {
		return nil, err
	}
	path := paths[0]
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	const limit = 32 << 20
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if err != nil {
		return nil, err
	}
	if len(b) > limit {
		return nil, errors.New("文件超过 32 MB")
	}
	text := strings.TrimPrefix(string(b), "\ufeff")
	if !playlist {
		return &Imported{Backup: text}, nil
	}
	d.mu.Lock()
	media := d.service.media
	d.mu.Unlock()
	return parsePlaylist(path, text, media), nil
}
func parsePlaylist(path, text string, media map[string]entry) *Imported {
	result := &Imported{Name: strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)), Files: []string{}}
	known := map[string]string{}
	for file, item := range media {
		known[item.path] = file
	}
	seen := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		name := strings.TrimSpace(line)
		if name == "" || strings.HasPrefix(name, "#") {
			continue
		}
		if !filepath.IsAbs(name) {
			name = filepath.Join(filepath.Dir(path), name)
		}
		file, ok := known[filepath.Clean(name)]
		if !ok {
			result.Missing++
			continue
		}
		if !seen[file] {
			result.Files = append(result.Files, file)
			seen[file] = true
		}
	}
	return result
}

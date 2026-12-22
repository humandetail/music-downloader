package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/egoist/mygo/audio"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Job struct {
	Song    Result `json:"song"`
	Bitrate string `json:"bitrate"`
	State   string `json:"state"`
	Message string `json:"message"`
	Repair  bool   `json:"repair"`
	Actual  string `json:"actual"`
}
type downloads struct {
	mu      sync.Mutex
	owner   *Desktop
	folder  string
	jobs    []Job
	cancel  context.CancelFunc
	current int
	closed  bool
	wg      sync.WaitGroup
}

func (d *Desktop) startQueue(folder string) (*downloads, error) {
	q := &downloads{owner: d, folder: folder, jobs: []Job{}, current: -1}
	data, err := d.read("queue:" + folder)
	if err != nil {
		return nil, err
	}
	if data != "" {
		if err = json.Unmarshal([]byte(data), &q.jobs); err != nil {
			return nil, err
		}
		for i, j := range q.jobs {
			if j.State == "running" || j.State == "waiting" {
				q.jobs[i].State = "paused"
				q.jobs[i].Message = "已暂停"
			}
		}
	}
	return q, nil
}
func (q *downloads) persist() error {
	data, _ := json.Marshal(q.jobs)
	return q.owner.Remember("queue:"+q.folder, string(data))
}
func (q *downloads) stop() {
	q.mu.Lock()
	q.closed = true
	if q.cancel != nil {
		q.cancel()
	}
	q.mu.Unlock()
	q.wg.Wait()
}
func (d *Desktop) Jobs() []Job {
	d.mu.Lock()
	defer d.mu.Unlock()
	q := d.service.queue
	q.mu.Lock()
	defer q.mu.Unlock()
	return append([]Job{}, q.jobs...)
}
func (d *Desktop) Enqueue(songs []Result, rate string, repair []string) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	q := d.service.queue
	q.mu.Lock()
	defer q.mu.Unlock()
	for _, file := range repair {
		item, ok := d.service.media[file]
		if !ok || filepath.IsAbs(file) || filepath.Base(file) != file {
			continue
		}
		s := item.song
		songs = append(songs, Result{ID: "repair:" + file, Source: "direct", Title: s.Title, Artist: s.Artist, Album: s.Album, Stem: s.Stem})
	}
	count := 0
	for _, song := range songs {
		song.Stem = filename(song.Stem)
		duplicate := false
		for _, j := range q.jobs {
			if (j.Song.ID == song.ID || j.Song.Stem == song.Stem) && (j.State == "running" || j.State == "waiting" || j.State == "paused") {
				duplicate = true
				break
			}
		}
		if duplicate {
			continue
		}
		if len(repair) == 0 {
			for _, entry := range d.service.media {
				if entry.song.Stem == song.Stem || (strings.EqualFold(entry.song.Title, song.Title) && strings.EqualFold(entry.song.Artist, song.Artist)) {
					duplicate = true
					break
				}
			}
		}
		if duplicate {
			continue
		}
		job := Job{Song: song, Bitrate: rate, Repair: len(repair) > 0, State: "waiting", Message: "等待中"}
		replaced := false
		for i, old := range q.jobs {
			if old.Song.ID == song.ID {
				q.jobs[i] = job
				replaced = true
				break
			}
		}
		if !replaced {
			q.jobs = append(q.jobs, job)
		}
		count++
	}
	return count, q.schedule()
}
func (d *Desktop) Control(id, action string) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	q := d.service.queue
	q.mu.Lock()
	defer q.mu.Unlock()
	for i := range q.jobs {
		j := &q.jobs[i]
		if j.Song.ID != id {
			continue
		}
		switch action {
		case "pause", "cancel":
			if j.State == "done" {
				return nil
			}
			if q.current == i {
				q.cancel()
			}
			j.State = "paused"
			j.Message = "已暂停"
			if action == "cancel" {
				j.State = "cancelled"
				j.Message = "已取消"
				clearPartial(q.partial(j.Song))
			}
		case "resume":
			if j.State == "paused" || j.State == "failed" || j.State == "cancelled" {
				j.State = "waiting"
				j.Message = "等待中"
			}
		}
		return q.schedule()
	}
	return errors.New("任务不存在")
}
func clearPartial(path string) {
	os.Remove(path)
	os.Remove(path + ".validator")
}
func (q *downloads) partial(song Result) string {
	return filepath.Join(q.folder, "songs", fmt.Sprintf(".%x.part", sha256.Sum256([]byte(song.ID))))
}

// A single worker keeps API calls ordered. All state transitions hold q.mu.
func (q *downloads) schedule() error {
	if err := q.persist(); err != nil {
		return err
	}
	if q.current >= 0 || q.closed {
		return nil
	}
	for i, job := range q.jobs {
		if job.State != "waiting" {
			continue
		}
		ctx, cancel := context.WithCancel(context.Background())
		q.current = i
		q.cancel = cancel
		q.jobs[i].State = "running"
		q.jobs[i].Message = "正在解析"
		q.wg.Go(func() {
			actual, err := q.run(ctx, job)
			q.mu.Lock()
			defer q.mu.Unlock()
			j := &q.jobs[i]
			if j.State == "cancelled" {
				clearPartial(q.partial(job.Song))
			}
			if ctx.Err() == nil || err == nil {
				j.Actual = actual
				if err != nil {
					j.State = "failed"
					j.Message = err.Error()
				} else {
					j.State = "done"
					j.Message = "已完成"
				}
			}
			cancel()
			q.cancel = nil
			q.current = -1
			if err := q.schedule(); err != nil {
				fmt.Fprintln(os.Stderr, err)
			}
		})
		break
	}
	return nil
}
func (q *downloads) progress(msg string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.jobs[q.current].State == "running" {
		q.jobs[q.current].Message = msg
	}
}
func (q *downloads) run(ctx context.Context, j Job) (string, error) {
	song := j.Song
	if j.Repair {
		found, err := matchLocalTrack(ctx, song)
		if err != nil {
			return "", err
		}
		found.Stem = song.Stem
		return "补全资料", q.extras(ctx, found)
	}
	part := q.partial(song)
	// The direct catalogue and the GD NetEase catalogue share track IDs.
	// Only the latter accepts a requested bitrate.
	if song.Source == "direct" && j.Bitrate != "128" {
		song.Source = "netease"
	}
	link, _, err := song.link(ctx, j.Bitrate)
	if err == nil {
		err = transfer(ctx, link, part, q.progress)
	}
	if err != nil && ctx.Err() == nil && !errors.Is(err, io.ErrUnexpectedEOF) {
		other := "direct"
		if song.Source == "direct" {
			other = "netease"
		}
		q.progress("正在匹配其他音源")
		var found Result
		var matchErr error
		if j.Song.Source == "direct" && other == "direct" {
			found = j.Song
		} else {
			found, matchErr = matchTrack(ctx, song, other)
		}
		if matchErr == nil {
			found.Stem = song.Stem
			song = found
			link, _, err = song.link(ctx, j.Bitrate)
			if err == nil {
				clearPartial(part)
				err = transfer(ctx, link, part, q.progress)
			}
		}
	}
	if err != nil {
		return "", err
	}
	file, err := os.Open(part)
	if err != nil {
		return "", err
	}
	dec, format, err := audio.NewDecoder(file)
	if err != nil {
		file.Close()
		clearPartial(part)
		return "", errors.New("音源文件无法解码")
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return "", err
	}
	seconds := float64(dec.Len()) / float64(dec.SampleRate())
	file.Close()
	ext := ".mp3"
	actual := "MP3"
	if seconds > 0 {
		actual = fmt.Sprintf("%.0f kbps", float64(info.Size())*8/seconds/1000)
	}
	if format == "flac" {
		ext = ".flac"
		actual = "FLAC"
	}
	q.progress("正在获取封面和歌词")
	extrasErr := q.extras(ctx, song)
	if extrasErr != nil && j.Song.Source == "direct" && song.Source != "direct" && ctx.Err() == nil {
		extrasErr = q.extras(ctx, j.Song)
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	cover, _ := os.ReadFile(filepath.Join(q.folder, "covers", song.Stem+".jpg"))
	lyric, _ := os.ReadFile(filepath.Join(q.folder, "lyrics", song.Stem+".lrc"))
	tmp := part + ext
	if err = os.Rename(part, tmp); err != nil {
		return "", err
	}
	defer os.Remove(tmp)
	os.Remove(part + ".validator")
	if err = writeTags(tmp, song.Title, song.Artist, song.Album, cover, string(lyric)); err != nil {
		return "", err
	}
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	target := filepath.Join(q.folder, "songs", song.Stem+ext)
	if err = os.Link(tmp, target); err != nil {
		return "", err
	}
	if extrasErr != nil {
		actual += " · 资料不全"
	}
	return actual, nil
}
func (q *downloads) extras(ctx context.Context, s Result) error {
	var failures []error
	cover := filepath.Join(q.folder, "covers", s.Stem+".jpg")
	if _, err := os.Stat(cover); os.IsNotExist(err) {
		link := s.Artwork
		if link == "" && s.Source == "direct" {
			var detail struct {
				Songs []struct{ Album struct{ PicURL string } }
			}
			err = api(ctx, "direct", "song/detail", s.Track, url.Values{"ids": {"[" + s.Track + "]"}}, &detail)
			if err == nil && len(detail.Songs) > 0 {
				link = detail.Songs[0].Album.PicURL
			}
		}
		if link == "" && s.Picture != "" {
			var pic struct{ URL string }
			if err = api(ctx, s.Source, "pic", s.Picture, url.Values{"size": {"500"}}, &pic); err == nil {
				link = pic.URL
			}
		}
		if link != "" {
			err = fetchCover(ctx, link, cover)
		} else {
			err = errors.New("缺少封面")
		}
		if err != nil {
			failures = append(failures, err)
		}
	}
	lyric := filepath.Join(q.folder, "lyrics", s.Stem+".lrc")
	if _, err := os.Stat(lyric); os.IsNotExist(err) {
		text, err := fetchLyrics(ctx, s)
		if err == nil {
			err = saveExtra(lyric, []byte(text))
		}
		if err != nil {
			failures = append(failures, err)
		}
	}
	return errors.Join(failures...)
}
func matchLocalTrack(ctx context.Context, song Result) (Result, error) {
	found, err := matchTrack(ctx, song, "direct")
	if err != nil && ctx.Err() == nil {
		return matchTrack(ctx, song, "netease")
	}
	return found, err
}

func fetchLyrics(ctx context.Context, s Result) (string, error) {
	var result struct {
		Lyric string
		Lrc   struct{ Lyric string }
	}
	kind := "lyric"
	if s.Source == "direct" {
		kind = "song/lyric"
	}
	if err := api(ctx, s.Source, kind, s.Lyric, url.Values{"lv": {"-1"}}, &result); err != nil {
		return "", err
	}
	if result.Lyric == "" {
		result.Lyric = result.Lrc.Lyric
	}
	if strings.TrimSpace(strings.TrimPrefix(result.Lyric, "\ufeff")) == "" {
		return "", errors.New("音源未提供歌词")
	}
	return result.Lyric, nil
}

func (d *Desktop) DownloadLyrics(file string, replace bool) error {
	d.mu.Lock()
	library := d.service
	item, ok := library.media[file]
	var found Result
	if ok && filepath.Base(file) == file {
		q := library.queue
		q.mu.Lock()
		for _, job := range q.jobs {
			if !job.Repair && job.State == "done" && job.Song.Stem == item.song.Stem && job.Song.Title == item.song.Title && job.Song.Artist == item.song.Artist {
				found = job.Song
				break
			}
		}
		q.mu.Unlock()
	}
	d.mu.Unlock()
	if !ok || item.song.Invalid {
		return errors.New("歌曲不可用")
	}
	ctx := context.Background()
	if found.Lyric == "" {
		var err error
		found, err = matchLocalTrack(ctx, Result{Title: item.song.Title, Artist: item.song.Artist})
		if err != nil {
			return err
		}
	}
	text, err := fetchLyrics(ctx, found)
	if err != nil {
		return err
	}
	d.scanMu.Lock()
	defer d.scanMu.Unlock()
	if d.service != library || library.media[file].path != item.path {
		return errors.New("曲库已变化，请重新选择歌曲")
	}
	path := item.song.Stem + ".lrc"
	if !filepath.IsAbs(file) {
		path = filepath.Join(library.folder, "lyrics", path)
		if err = os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			return err
		}
	}
	if !replace {
		return saveExtra(path, []byte(text))
	}
	return replaceText(path, text)
}

func saveExtra(path string, data []byte) error {
	file, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	_, err = file.Write(data)
	closeErr := file.Close()
	if err != nil {
		os.Remove(path)
		return err
	}
	return closeErr
}
func fetchCover(ctx context.Context, link, path string) error {
	req, err := request(ctx, link)
	if err != nil {
		return err
	}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 12<<20))
	if err != nil {
		return err
	}
	if !strings.HasPrefix(http.DetectContentType(data), "image/") {
		return errors.New("封面无效")
	}
	return saveExtra(path, data)
}

var byteRange = regexp.MustCompile(`^bytes ([0-9]+)-([0-9]+)/([0-9]+)$`)

func transfer(ctx context.Context, link, path string, progress func(string)) error {
	req, err := request(ctx, link)
	if err != nil {
		return err
	}
	var offset int64
	validatorFile := path + ".validator"
	validator, _ := os.ReadFile(validatorFile)
	if stat, e := os.Stat(path); e == nil && len(validator) > 0 && stat.Size() > 0 {
		offset = stat.Size()
		req.Header.Set("Range", fmt.Sprintf("bytes=%d-", offset))
		req.Header.Set("If-Range", string(validator))
	}
	req.Header.Set("Accept-Encoding", "identity")
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	flags := os.O_CREATE | os.O_WRONLY
	expected := resp.ContentLength
	identity := resp.Header.Get("ETag")
	if identity == "" || strings.HasPrefix(identity, "W/") {
		identity = resp.Header.Get("Last-Modified")
	}
	switch resp.StatusCode {
	case 200:
		flags |= os.O_TRUNC
		offset = 0
	case 206:
		match := byteRange.FindStringSubmatch(resp.Header.Get("Content-Range"))
		if match == nil || offset == 0 {
			return errors.New("无效的续传响应")
		}
		start, e1 := strconv.ParseInt(match[1], 10, 64)
		end, e2 := strconv.ParseInt(match[2], 10, 64)
		total, e3 := strconv.ParseInt(match[3], 10, 64)
		if e1 != nil || e2 != nil || e3 != nil || start != offset || end < start || end != total-1 || (expected >= 0 && expected != total-start) {
			return errors.New("续传位置或长度不匹配")
		}
		if identity != "" && identity != string(validator) {
			return errors.New("音源文件已变更")
		}
		expected = total - start
		flags |= os.O_APPEND
	case 416:
		if offset > 0 && identity == string(validator) && resp.Header.Get("Content-Range") == fmt.Sprintf("bytes */%d", offset) && validHeader(path) {
			return nil
		}
		clearPartial(path)
		return errors.New("分段已失效，请重试")
	default:
		return fmt.Errorf("下载失败 %s", resp.Status)
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	file, err := os.OpenFile(path, flags, 0600)
	if err != nil {
		return err
	}
	defer file.Close()
	if offset == 0 {
		if err = os.WriteFile(validatorFile, []byte(identity), 0600); err != nil {
			return err
		}
	}
	start := time.Now()
	last := start
	buf := make([]byte, 65536)
	var written int64
	for {
		n, e := resp.Body.Read(buf)
		if n > 0 {
			if _, err = file.Write(buf[:n]); err != nil {
				return err
			}
			written += int64(n)
			if time.Since(last) > 250*time.Millisecond {
				speed := float64(written) / time.Since(start).Seconds() / 1024
				status := fmt.Sprintf("%.1f MB", float64(written+offset)/1048576)
				if resp.ContentLength > 0 {
					status = fmt.Sprintf("%d%%", 100*(written+offset)/(offset+resp.ContentLength))
				}
				progress(fmt.Sprintf("%s · %.0f KB/s", status, speed))
				last = time.Now()
			}
		}
		if e == io.EOF {
			break
		}
		if e != nil {
			return e
		}
	}
	if expected >= 0 && written != expected {
		if written > expected {
			clearPartial(path)
		}
		return io.ErrUnexpectedEOF
	}
	if err = file.Sync(); err != nil {
		return err
	}
	if !validHeader(path) {
		clearPartial(path)
		return errors.New("未返回 MP3 或 FLAC")
	}
	return nil
}

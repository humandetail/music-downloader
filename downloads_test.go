package main

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRange(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Range") != "bytes=4-" || r.Header.Get("If-Range") != `"abc"` {
			t.Error("missing Range")
		}
		if r.URL.Path == "/resume" {
			w.Header().Set("Content-Range", "bytes 4-6/7")
			w.WriteHeader(206)
			w.Write([]byte("abc"))
			return
		}
		w.Write([]byte("ID3xy"))
	}))
	defer server.Close()
	path := filepath.Join(t.TempDir(), "song.part")
	for route, want := range map[string]string{"/resume": "ID3xabc", "/restart": "ID3xy"} {
		os.WriteFile(path, []byte("ID3x"), 0600)
		os.WriteFile(path+".validator", []byte(`"abc"`), 0600)
		if err := transfer(context.Background(), server.URL+route, path, func(string) {}); err != nil {
			t.Fatal(err)
		}
		if data, _ := os.ReadFile(path); string(data) != want {
			t.Fatal(string(data))
		}
	}
}
func TestIndexQueueRestart(t *testing.T) {
	dir := t.TempDir()
	d := Desktop{}
	if err := d.openDB(dir); err != nil {
		t.Fatal(err)
	}
	d.Remember("folder", dir)
	if _, err := d.Connect(false); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "songs", "test.mp3"), []byte("garbage"), 0600); err != nil {
		t.Fatal(err)
	}
	songs, err := d.Library()
	if err != nil || len(songs) != 1 || !songs[0].Invalid {
		t.Fatal(songs, err)
	}
	d.Hide("test.mp3", true)
	songs, err = d.Library()
	if err != nil || !songs[0].Hidden {
		t.Fatal(songs, err)
	}
	d.Remember("queue:"+dir, `[{"song":{"id":"one"},"state":"running"}]`)
	d.close()
	if err := d.openDB(dir); err != nil {
		t.Fatal(err)
	}
	d.service = nil
	defer d.close()
	if _, err = d.Connect(false); err != nil {
		t.Fatal(err)
	}
	if d.Jobs()[0].State != "paused" {
		t.Fatal("not paused")
	}
	if err = d.Control("one", "cancel"); err != nil || d.Jobs()[0].State != "cancelled" {
		t.Fatal(err)
	}
}
func TestLyrics(t *testing.T) {
	lines := parseLyrics("[offset:-200]\n[00:03.002][00:01.2]hello")
	if len(lines) != 2 || lines[0][1] != 1000 || lines[1][1] != 2802 {
		t.Fatal(lines)
	}
}
func TestOnline(t *testing.T) {
	if os.Getenv("SY_ONLINE") == "" {
		t.Skip("opt-in")
	}
	dir := t.TempDir()
	d := Desktop{}
	if err := d.openDB(dir); err != nil {
		t.Fatal(err)
	}
	defer d.close()
	d.Remember("folder", dir)
	if _, err := d.Connect(false); err != nil {
		t.Fatal(err)
	}
	results, err := d.Search("auto", "song", "江南", 1)
	if err != nil || len(results) == 0 {
		t.Fatal(err)
	}
	t.Log(results[0].Title, results[0].Source)
	if _, err = d.Enqueue(results[:1], "320", nil); err != nil {
		t.Fatal(err)
	}
	for range 90 {
		time.Sleep(time.Second)
		j := d.Jobs()[0]
		if j.State == "done" {
			t.Log(j.Actual)
			imported, err := d.Library()
			if err != nil || len(imported) != 1 || imported[0].Title != results[0].Title || imported[0].Invalid {
				t.Fatal(imported, err)
			}
			item := imported[0]
			t.Log("cover", item.Cover != "", "lyrics", item.Lyrics)
			if err := d.Edit(item.File, "中文标签测试", "歌手", "专辑"); err != nil {
				t.Fatal(err)
			}
			updated, err := d.Library()
			if err != nil || updated[0].Title != "中文标签测试" || updated[0].Artist != "歌手" {
				t.Fatal(updated, err)
			}
			return
		}
		if j.State == "failed" {
			t.Fatal(strings.Split(j.Message, "?")[0])
		}
	}
	t.Fatal("timeout")
}

func TestChineseTags(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample.mp3")
	if err := os.WriteFile(path, append([]byte{'I', 'D', '3', 3, 0, 0, 0, 0, 0, 0}, make([]byte, 2048)...), 0600); err != nil {
		t.Fatal(err)
	}
	for _, title := range []string{"歌曲", "新的标题"} {
		if err := writeTags(path, title, "歌手", "专辑", nil, "[00:00.01]中文歌词"); err != nil {
			t.Fatal(err)
		}
		meta, err := readMetadata(path)
		if err != nil {
			t.Fatal(err)
		}
		if meta.Title() != title || meta.Artist() != "歌手" {
			t.Fatal(meta.Title(), meta.Artist())
		}
	}
}

func TestRejectInvalidResume(t *testing.T) {
	for _, tc := range []struct{ span, tag string }{
		{"bytes 4-6/12", "old"}, {"bytes 4-7/8", "old"}, {"bytes 4-6/7", "changed"}, {"bytes 3-5/6", "old"},
	} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Range", tc.span)
			w.Header().Set("ETag", tc.tag)
			w.WriteHeader(206)
			w.Write([]byte("abc"))
		}))
		path := filepath.Join(t.TempDir(), "test.part")
		os.WriteFile(path, []byte("ID3x"), 0600)
		os.WriteFile(path+".validator", []byte("old"), 0600)
		err := transfer(context.Background(), server.URL, path, func(string) {})
		server.Close()
		if err == nil {
			t.Fatal(tc)
		}
		if raw, _ := os.ReadFile(path); string(raw) != "ID3x" {
			t.Fatal("invalid append", tc)
		}
	}
}

func TestInterruptedDownloadResumes(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("ETag", `"same"`)
		if r.Header.Get("Range") == "" {
			w.Header().Set("Content-Length", "7")
			w.Write([]byte("ID3x"))
			return
		}
		if r.Header.Get("Range") != "bytes=4-" || r.Header.Get("If-Range") != `"same"` {
			t.Error(r.Header)
		}
		w.Header().Set("Content-Range", "bytes 4-6/7")
		w.WriteHeader(206)
		w.Write([]byte("abc"))
	}))
	defer server.Close()
	path := filepath.Join(t.TempDir(), "test.part")
	if err := transfer(context.Background(), server.URL, path, func(string) {}); err != io.ErrUnexpectedEOF {
		t.Fatal(err)
	}
	if err := transfer(context.Background(), server.URL, path, func(string) {}); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(path); string(raw) != "ID3xabc" {
		t.Fatal("resume mismatch")
	}
}

type lyricTransport func(*http.Request) (*http.Response, error)

func (f lyricTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestDownloadLyrics(t *testing.T) {
	dir := t.TempDir()
	d := Desktop{}
	if err := d.openDB(dir); err != nil {
		t.Fatal(err)
	}
	defer d.close()
	if _, err := d.connectFolder(dir); err != nil {
		t.Fatal(err)
	}
	other := t.TempDir()
	d.service.dirs = []string{other}
	for _, folder := range []string{filepath.Join(dir, "songs"), other} {
		if err := os.WriteFile(filepath.Join(folder, "歌 - 人.wav"), []byte("audio"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.Library(); err != nil {
		t.Fatal(err)
	}
	q := d.service.queue
	q.jobs = []Job{{State: "done", Song: Result{Title: "歌", Artist: "人", Stem: "歌 - 人", Source: "direct", Lyric: "42"}}}
	old := client
	defer func() { client = old }()
	lyric := "原词"
	wantID := "42"
	client = &http.Client{Transport: lyricTransport(func(r *http.Request) (*http.Response, error) {
		body := ""
		switch r.URL.Path {
		case "/api/search/get/web":
			if wantID == "42" {
				t.Fatal("ignored saved track ID")
			}
			body = `{"result":{"songs":[{"name":"歌","artists":[{"name":"人"}],"id":43}]}}`
		case "/api/song/lyric":
			if r.URL.Query().Get("id") != wantID {
				t.Fatal(r.URL)
			}
			body = `{"lrc":{"lyric":"` + lyric + `"}}`
		default:
			t.Fatal(r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	name := "歌 - 人.wav"
	check := func(path, want string) {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil || string(b) != want {
			t.Fatal(path, string(b), err)
		}
	}
	path := filepath.Join(dir, "lyrics", "歌 - 人.lrc")
	if err := d.DownloadLyrics(name, false); err != nil {
		t.Fatal(err)
	}
	check(path, "原词")
	lyric = " "
	if d.DownloadLyrics(name, true) == nil {
		t.Fatal("accepted empty lyrics")
	}
	check(path, "原词")
	lyric = "新词"
	if d.DownloadLyrics(name, false) == nil {
		t.Fatal("overwrote without confirmation")
	}
	if err := d.DownloadLyrics(name, true); err != nil {
		t.Fatal(err)
	}
	check(path, "新词")
	check(filepath.Join(dir, "songs", name), "audio")
	wantID = "43"
	if err := d.DownloadLyrics(filepath.Join(other, name), false); err != nil {
		t.Fatal(err)
	}
	check(filepath.Join(other, "歌 - 人.lrc"), "新词")
	songs, err := d.Library()
	if err != nil || len(songs) != 2 || !songs[0].Lyrics || !songs[1].Lyrics {
		t.Fatal(songs, err)
	}
}

func TestPlaylistDetails(t *testing.T) {
	old := client
	defer func() { client = old; health.Delete("direct") }()
	batches := 0
	client = &http.Client{Transport: lyricTransport(func(r *http.Request) (*http.Response, error) {
		var body strings.Builder
		switch r.URL.Path {
		case "/api/v6/playlist/detail":
			if r.URL.Query().Get("id") != "42" {
				t.Fatal(r.URL)
			}
			body.WriteString(`{"code":200,"playlist":{"trackCount":112,"trackIds":[`)
			for i := 1; i <= 112; i++ {
				if i > 1 {
					body.WriteString(",")
				}
				fmt.Fprintf(&body, `{"id":%d}`, i)
			}
			body.WriteString(`],"tracks":[`)
			for i := 1; i <= 10; i++ {
				if i > 1 {
					body.WriteString(",")
				}
				fmt.Fprintf(&body, `{"id":%d,"name":"song"}`, i)
			}
			body.WriteString("]}}")
		case "/api/song/detail":
			batches++
			ids := strings.Split(strings.Trim(r.URL.Query().Get("ids"), "[]"), ",")
			if len(ids) > 100 || batches == 1 && ids[0] != "11" {
				t.Fatal(ids)
			}
			body.WriteString(`{"code":200,"songs":[`)
			for i := len(ids) - 1; i >= 0; i-- {
				if ids[i] == "112" {
					continue
				}
				fmt.Fprintf(&body, `{"id":%s,"name":"song"}`, ids[i])
				if i > 0 {
					body.WriteString(",")
				}
			}
			body.WriteString("]}")
		default:
			t.Fatal(r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body.String()))}, nil
	})}
	d := Desktop{}
	rows, err := d.Search("auto", "playlist", "https://music.163.com/playlist?id=42", 1)
	if err != nil || len(rows) != 111 || batches != 2 || d.Health()["direct"] != "已加载 111/112 首" {
		t.Fatal(err, len(rows), batches, d.Health())
	}
	for i, row := range rows {
		if row.ID != fmt.Sprint("direct:", i+1) {
			t.Fatal(i, row)
		}
	}
}

func TestDeleteSong(t *testing.T) {
	dir, extra := t.TempDir(), t.TempDir()
	d := Desktop{}
	if err := d.openDB(dir); err != nil {
		t.Fatal(err)
	}
	defer d.close()
	if _, err := d.connectFolder(dir); err != nil {
		t.Fatal(err)
	}
	d.service.dirs = []string{extra}
	main := filepath.Join(dir, "songs")
	paths := []string{filepath.Join(main, "a.mp3"), filepath.Join(main, "a.flac"), filepath.Join(dir, "covers", "a.jpg"), filepath.Join(dir, "lyrics", "a.lrc"), filepath.Join(extra, "a.wav"), filepath.Join(extra, "a.png"), filepath.Join(extra, "a.lrc")}
	for _, path := range paths {
		if err := os.WriteFile(path, []byte("test"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.Library(); err != nil {
		t.Fatal(err)
	}
	if d.DeleteSong("a.mp3", extra) == nil || d.DeleteSong(paths[5], extra) == nil {
		t.Fatal("accepted unindexed path or stale directory")
	}
	if err := os.Rename(paths[0], paths[0]+".old"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths[0], []byte("replacement"), 0600); err != nil {
		t.Fatal(err)
	}
	if d.DeleteSong("a.mp3", main) == nil {
		t.Fatal("deleted a replacement before rescanning")
	}
	if _, err := d.Library(); err != nil {
		t.Fatal(err)
	}
	d.service.queue.jobs = []Job{{State: "waiting", Song: Result{Stem: "a"}}}
	if d.DeleteSong("a.mp3", main) == nil {
		t.Fatal("active download")
	}
	d.service.queue.jobs = nil
	if err := d.DeleteSong("a.mp3", main); err != nil {
		t.Fatal(err)
	}
	for _, path := range paths[1:] {
		if _, err := os.Stat(path); err != nil {
			t.Fatal(err)
		}
	}
	if err := d.DeleteSong("a.flac", main); err != nil {
		t.Fatal(err)
	}
	if err := d.DeleteSong(paths[4], extra); err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatal(path, err)
		}
	}
	if songs, err := d.Library(); err != nil || len(songs) != 0 {
		t.Fatal(songs, err)
	}
}

func TestGDSources(t *testing.T) {
	d := Desktop{}
	if err := d.openDB(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	defer d.close()
	old, next := client, gdLimit.next
	defer func() { client = old; gdLimit.next = next; health.Delete("newsource") }()
	page := `<p>[动态更新] 当前可用音乐源：<b>netease、joox、bilibili</b></p>
	<p>source：音乐源。选填，参数值netease（默认）、tencent、kuwo、tidal、qobuz、joox、bilibili、apple、ytmusic、spotify。部分音乐源暂不开放</p>`
	client = &http.Client{Transport: lyricTransport(func(r *http.Request) (*http.Response, error) {
		if r.URL.Host != "music-api.gdstudio.xyz" || r.URL.Path != "/api.php" {
			t.Fatal(r.URL)
		}
		body := page
		if r.URL.RawQuery != "" {
			if r.URL.Query().Get("source") != "newsource" || r.URL.Query().Get("types") != "search" {
				t.Fatal(r.URL)
			}
			body = `[{"id":"track1","name":"test"}]`
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body))}, nil
	})}
	refresh := func() (map[string]bool, error) {
		gdLimit.next = time.Time{}
		return d.GDSources(true)
	}
	status, err := refresh()
	if err != nil || len(status) != 10 || !status["bilibili"] || !status["joox"] || !status["netease"] || status["kuwo"] {
		t.Fatal(status, err)
	}
	page = strings.Replace(page, "netease、joox、bilibili", "kuwo、newsource", 1)
	status, err = refresh()
	if err != nil || !status["kuwo"] || !status["newsource"] || status["joox"] {
		t.Fatal(status, err)
	}
	page = "<html>Service temporarily unavailable</html>"
	if _, err = refresh(); err == nil {
		t.Fatal("accepted error page")
	}
	status, err = d.GDSources(false)
	if err != nil || !status["newsource"] || len(status) != 11 {
		t.Fatal(status, err)
	}
	gdLimit.next = time.Time{}
	rows, err := d.Search("newsource", "song", "test", 1)
	if err != nil || len(rows) != 1 || rows[0].ID != "newsource:track1" || rows[0].Source != "newsource" {
		t.Fatal(rows, err)
	}
}

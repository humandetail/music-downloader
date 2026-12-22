package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo"
	_ "github.com/mattn/go-sqlite3"
)

type Desktop struct {
	updating             atomic.Bool
	main, mini, floating *mygo.Window
	db                   *sql.DB
	mu                   sync.Mutex
	scanMu               sync.Mutex
	service              *service
	audio                engine
	separation           *separation
	unavailable          []string
	keysMu               sync.Mutex
}
type service struct {
	folder  string
	dirs    []string
	media   map[string]entry
	queue   *downloads
	stamps  map[string]time.Time
	scanned time.Time
}
type Connection struct {
	Songs       []Song   `json:"songs"`
	Recovered   []string `json:"recovered"`
	Folder      string   `json:"folder"`
	Dirs        []string `json:"dirs"`
	Session     string   `json:"session"`
	Collection  string   `json:"collection"`
	Unavailable []string `json:"unavailable"`
}

func (d *Desktop) openDB(dir string) error {
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	db, err := sql.Open("sqlite3", filepath.Join(dir, "player.sqlite3"))
	if err != nil {
		return err
	}
	db.SetMaxOpenConns(1)
	d.db = db
	_, err = db.Exec("CREATE TABLE IF NOT EXISTS settings(key TEXT PRIMARY KEY,value TEXT NOT NULL); CREATE TABLE IF NOT EXISTS tracks(path TEXT PRIMARY KEY,stamp INTEGER,metadata TEXT,hidden INTEGER DEFAULT 0)")
	return err
}
func (d *Desktop) Preferences() (string, error) {
	return d.read("preferences")
}
func (d *Desktop) Remember(key, value string) error {
	_, err := d.db.Exec("INSERT INTO settings(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value", key, value)
	return err
}
func (d *Desktop) read(key string) (string, error) {
	var value string
	err := d.db.QueryRow("SELECT value FROM settings WHERE key=?", key).Scan(&value)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return value, err
}
func initialFolder(executable string) string {
	for dir := filepath.Dir(executable); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		if _, err := os.Stat(filepath.Join(dir, "music_downloader.py")); err == nil {
			return filepath.Join(dir, "music")
		}
	}
	home, _ := os.UserHomeDir()
	return filepath.Join(home, "Music", "声屿")
}
func (d *Desktop) Connect(choose bool) (*Connection, error) {
	executable, err := os.Executable()
	if err != nil {
		return nil, err
	}
	folder, err := d.read("folder")
	if err != nil {
		return nil, err
	}
	if folder == "" {
		folder = initialFolder(executable)
	}
	if choose {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: d.main, Title: "选择包含 songs、covers 和 lyrics 的曲库目录", DefaultPath: folder, Directory: true, CreateDirectories: true})
		if err != nil || len(paths) == 0 {
			return nil, err
		}
		folder = paths[0]
	}
	return d.connectFolder(folder)
}

// Stage the new library before replacing any live state.
func (d *Desktop) connectFolder(folder string) (*Connection, error) {
	d.scanMu.Lock()
	defer d.scanMu.Unlock()
	for _, sub := range []string{"songs", "covers", "lyrics"} {
		if err := os.MkdirAll(filepath.Join(folder, sub), 0755); err != nil {
			return nil, err
		}
	}
	next := &service{folder: folder, dirs: []string{}}
	dirs, err := d.read("dirs:" + folder)
	if err != nil {
		return nil, err
	}
	if dirs != "" {
		if err = json.Unmarshal([]byte(dirs), &next.dirs); err != nil {
			return nil, err
		}
	}
	d.mu.Lock()
	old := d.service
	d.mu.Unlock()
	if old != nil && old.folder == folder {
		next.queue = old.queue
	} else {
		next.queue, err = d.startQueue(folder)
		if err != nil {
			return nil, err
		}
	}
	d.keysMu.Lock()
	info := &Connection{Folder: folder, Dirs: next.dirs, Unavailable: d.unavailable, Recovered: []string{}}
	d.keysMu.Unlock()
	var session struct {
		Queue              []string
		Original           []string
		Previous, Upcoming []string
		Volume             *float64
		Position           float64
		Muted              bool
		Mode               string
		File               string
	}
	var collection struct {
		Offsets map[string]int
		Likes   []string
		Lists   []struct {
			Name  string
			Files []string
		}
		History []struct {
			File  string
			Last  int64
			Count int
		}
		Smart []struct {
			Name, Artist, Album, Format string
			MinPlays, WithinDays        int
			Liked, Lyrics               bool
		}
	}
	for _, item := range []struct {
		key, label string
		schema     any
		dst        *string
	}{
		{folder, "播放进度", &session, &info.Session},
		{"collection:" + folder, "歌单记录", &collection, &info.Collection},
	} {
		value, err := d.read(item.key)
		if err != nil {
			return nil, err
		}
		if value == "" {
			continue
		}
		valid := json.Unmarshal([]byte(value), item.schema) == nil
		if item.key == folder {
			valid = valid && session.Queue != nil && session.Volume != nil && *session.Volume >= 0 && *session.Volume <= 1 && session.Position >= 0
		} else {
			valid = valid && collection.Likes != nil && collection.Lists != nil && collection.History != nil
			for _, list := range collection.Lists {
				if list.Files == nil {
					valid = false
				}
			}
		}
		if !valid {
			if err = d.Remember("recovery:"+item.key, value); err != nil {
				return nil, err
			}
			info.Recovered = append(info.Recovered, item.label)
			continue
		}
		*item.dst = value
	}
	info.Songs, err = d.scan(next)
	if err != nil {
		return nil, err
	}
	if err = d.Remember("folder", folder); err != nil {
		return nil, err
	}
	d.mu.Lock()
	d.service = next
	d.mu.Unlock()
	if old != nil && old.queue != next.queue {
		old.queue.stop()
	}
	return info, nil
}
func (d *Desktop) close() {
	d.CancelKaraoke()
	d.scanMu.Lock()
	defer d.scanMu.Unlock()
	d.mu.Lock()
	defer d.mu.Unlock()
	d.audio.close()
	if d.service != nil {
		d.service.queue.stop()
	}
	d.db.Close()
}

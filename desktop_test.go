package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/egoist/mygo/audio"
)

func TestResumeAndCollection(t *testing.T) {
	dir := t.TempDir()
	d := &Desktop{}
	if err := d.openDB(dir); err != nil {
		t.Fatal(err)
	}
	values := map[string]string{
		"folder":            "/music",
		"/music":            `{"file":"江南.mp3","queue":["江南.mp3"],"position":42,"volume":0.8,"muted":false}`,
		"collection:/music": `{"likes":["江南.mp3"],"lists":[],"history":[]}`,
		"collection:/other": `{"likes":[],"lists":[],"history":[]}`,
	}
	for k, v := range values {
		if err := d.Remember(k, v); err != nil {
			t.Fatal(err)
		}
	}
	d.close()
	if err := d.openDB(dir); err != nil {
		t.Fatal(err)
	}
	defer d.close()
	for k, want := range values {
		if got, err := d.read(k); err != nil || got != want {
			t.Errorf("%s: %q %v", k, got, err)
		}
	}
}

func TestLoadAndSeek(t *testing.T) {
	dir := t.TempDir()
	if err := os.Mkdir(filepath.Join(dir, "songs"), 0700); err != nil {
		t.Fatal(err)
	}
	var wav bytes.Buffer
	sound := audio.NewSound(44100, 1, make([]float32, 44100*3))
	if err := sound.WriteWAV(&wav); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "songs", "测试.wav"), wav.Bytes(), 0600); err != nil {
		t.Fatal(err)
	}
	d := Desktop{service: &service{folder: dir, media: map[string]entry{"测试.wav": {path: filepath.Join(dir, "songs", "测试.wav")}}}}
	defer d.audio.close()
	if _, err := d.Load("../other.wav", 1, 0, 0); err == nil {
		t.Fatal("accepted path outside songs")
	}
	length, err := d.Load("测试.wav", 2, 0, 0)
	if err != nil || length != 3 {
		t.Fatalf("length %f, err %v", length, err)
	}
	if _, err = d.Audio(2, "seek", 1.5); err != nil {
		t.Fatal(err)
	}
	d.Audio(1, "seek", 0)
	if got, err := d.Audio(2, "position", 0); err != nil || got != 1.5 {
		t.Fatalf("position %f, err %v", got, err)
	}
}

func TestFailedSwitchKeepsLibrary(t *testing.T) {
	d := Desktop{}
	if err := d.openDB(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	defer d.close()
	folder := t.TempDir()
	if _, err := d.connectFolder(folder); err != nil {
		t.Fatal(err)
	}
	first := d.service
	next := t.TempDir()
	if err := d.Remember("queue:"+next, "{"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.connectFolder(next); err == nil {
		t.Fatal("invalid queue accepted")
	}
	saved, err := d.read("folder")
	if err != nil || saved != folder || d.service != first || first.queue.closed {
		t.Fatal("lost live library", saved, err)
	}
}

func TestRecoverSession(t *testing.T) {
	d := Desktop{}
	if err := d.openDB(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	defer d.close()
	folder := t.TempDir()
	damaged := `{"queue":null}`
	if err := d.Remember(folder, damaged); err != nil {
		t.Fatal(err)
	}
	info, err := d.connectFolder(folder)
	if err != nil || len(info.Recovered) != 1 || info.Session != "" {
		t.Fatal(info, err)
	}
	if backup, err := d.read("recovery:" + folder); err != nil || backup != damaged {
		t.Fatal(backup, err)
	}
}

func TestIdleScanAndFolderChanges(t *testing.T) {
	d := Desktop{}
	if err := d.openDB(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	defer d.close()
	folder := t.TempDir()
	nested := filepath.Join(folder, "songs", "album")
	if err := os.MkdirAll(nested, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := d.connectFolder(folder); err != nil {
		t.Fatal(err)
	}
	if d.LibraryChanged() {
		t.Fatal("idle directory should not require scanning")
	}
	if err := os.WriteFile(filepath.Join(nested, "song.wav"), []byte("test"), 0600); err != nil {
		t.Fatal(err)
	}
	if !d.LibraryChanged() {
		t.Fatal("nested addition was missed")
	}
	songs, err := d.Library()
	if err != nil || len(songs) != 1 || d.LibraryChanged() {
		t.Fatal(songs, err)
	}
	if err := os.WriteFile(filepath.Join(folder, "lyrics", "new.lrc"), []byte("lyrics"), 0600); err != nil {
		t.Fatal(err)
	}
	if !d.LibraryChanged() {
		t.Fatal("lyrics change was missed")
	}
}

func BenchmarkLibraryPolling(b *testing.B) {
	d := Desktop{}
	if err := d.openDB(b.TempDir()); err != nil {
		b.Fatal(err)
	}
	defer d.close()
	folder := b.TempDir()
	if err := os.Mkdir(filepath.Join(folder, "songs"), 0700); err != nil {
		b.Fatal(err)
	}
	for i := range 334 {
		if err := os.WriteFile(filepath.Join(folder, "songs", strconv.Itoa(i)+".wav"), []byte("sample"), 0600); err != nil {
			b.Fatal(err)
		}
	}
	if _, err := d.connectFolder(folder); err != nil {
		b.Fatal(err)
	}
	b.Run("Full", func(b *testing.B) {
		for b.Loop() {
			if _, err := d.Library(); err != nil {
				b.Fatal(err)
			}
		}
	})
	b.Run("Idle", func(b *testing.B) {
		for b.Loop() {
			if d.LibraryChanged() {
				b.Fatal("unexpected change")
			}
		}
	})
}

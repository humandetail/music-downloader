package main

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func TestBackingSwitch(t *testing.T) {
	dir := t.TempDir()
	for _, key := range []string{"HOME", "XDG_CACHE_HOME", "LocalAppData"} {
		t.Setenv(key, dir)
	}
	original := toneTrack(t, "song.wav", .5)
	backing := toneTrack(t, "instrumental.wav", .1)
	source := original.file.Name()
	original.file.Close()
	backing.file.Close()
	file := "song.wav"
	d := Desktop{service: &service{media: map[string]entry{file: {path: source, song: Song{File: file}}}}}
	defer d.audio.close()
	if _, err := d.Karaoke("../song.wav"); err == nil {
		t.Fatal("accepted unknown track")
	}
	if _, err := d.Load(file, 1, .25, .6); err != nil {
		t.Fatal(err)
	}
	cache, err := backingPath(source)
	if err != nil {
		t.Fatal(err)
	}
	if err = d.SwitchBacking(file, 1, true); err == nil || d.audio.stream.head.file.Name() != source {
		t.Fatal("failed switch interrupted playback")
	}
	if err = os.MkdirAll(filepath.Dir(cache), 0700); err != nil {
		t.Fatal(err)
	}
	if err = os.Rename(backing.file.Name(), cache); err != nil {
		t.Fatal(err)
	}
	if n, err := d.Karaoke(file); err != nil || n != 100 || d.separation != nil {
		t.Fatal(n, err)
	}
	if err = d.SwitchBacking(file, 0, true); err == nil {
		t.Fatal("stale switch")
	}
	for _, on := range []bool{true, false} {
		if err = d.SwitchBacking(file, 1, on); err != nil {
			t.Fatal(err)
		}
		cursor := d.Cursor(1, false)
		if cursor.File != file || cursor.Position != .25 || d.audio.player.Playing() || d.audio.player.Volume() != .6 {
			t.Fatal(cursor, d.audio.player.Volume())
		}
		if (d.audio.stream.head.file.Name() == cache) != on {
			t.Fatal("wrong audio source")
		}
	}
	d.audio.close()
	if err = os.Truncate(source, 42); err != nil {
		t.Fatal(err)
	}
	if path, err := backingPath(source); err != nil || path == cache {
		t.Fatal("reused stale backing")
	}
}

func TestCancelKaraoke(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { <-ctx.Done(); close(done) }()
	d := Desktop{separation: &separation{cancel: cancel, done: done}}
	d.CancelKaraoke()
	if ctx.Err() == nil || d.separation != nil {
		t.Fatal("job still running")
	}
}

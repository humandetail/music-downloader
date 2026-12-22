package main

import (
	"io"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestPlaylistAndCopies(t *testing.T) {
	root := t.TempDir()
	d := Desktop{service: &service{media: map[string]entry{}}}
	for name, content := range map[string]string{"风.wav": "123", "a.wav": "123", "b.wav": "321", "hidden.wav": "123"} {
		path := filepath.Join(root, name)
		if err := os.WriteFile(path, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		d.service.media[name] = entry{path: path, song: Song{File: name, Size: int64(len(content)), Hidden: name == "hidden.wav"}}
	}
	groups, err := d.Copies()
	if err != nil || !reflect.DeepEqual(groups, [][]string{{"a.wav", "风.wav"}}) {
		t.Fatal(groups, err)
	}
	list := parsePlaylist(filepath.Join(root, "歌单.m3u8"), "#EXTM3U\r\n./风.wav\r\n"+filepath.Join(root, "b.wav")+"\n风.wav\nmissing.wav", d.service.media)
	if list.Missing != 1 || list.Name != "歌单" || !reflect.DeepEqual(list.Files, []string{"风.wav", "b.wav"}) {
		t.Fatal(list)
	}
}

type testSink struct{ samples []float32 }

func (s *testSink) available() (int, int, error) { return 83, 0, nil }
func (s *testSink) write(p []float32) error      { s.samples = append(s.samples, p...); return nil }
func (s *testSink) close()                       {}

func TestDirectStream(t *testing.T) {
	stream := &pipeline{head: toneTrack(t, "one.wav", .5), next: toneTrack(t, "two.wav", -.5), rate: 8000, channels: 1, gain: 1}
	p := directPlayer{stream: stream}
	defer p.Close()
	p.SetVolume(.5)
	sink := new(testSink)
	if err := p.render(sink); err != io.EOF {
		t.Fatal(err)
	}
	if len(sink.samples) != 16000 || p.Position() != 2*time.Second {
		t.Fatal(len(sink.samples), p.Position())
	}
	if sink.samples[7999] < .24 || sink.samples[8000] > -.24 {
		t.Fatal("gap at transition")
	}
	p.Seek(250 * time.Millisecond)
	if p.Position() != 250*time.Millisecond {
		t.Fatal(p.Position())
	}
}

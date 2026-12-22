package main

import (
	"errors"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/audio"
	_ "github.com/egoist/mygo/audio/aac"
	_ "github.com/egoist/mygo/audio/flac"
	_ "github.com/egoist/mygo/audio/mp3"
	_ "github.com/egoist/mygo/audio/vorbis"
)

type OutputFailure struct {
	ID      int    `json:"id"`
	Message string `json:"message"`
}

var outputError = mygo.NewEvent[OutputFailure]("outputError")

func (d *Desktop) PlaybackOutput(mode string) error {
	if mode != "" && mode != "source" && mode != "exclusive" {
		return errors.New("无效的输出模式")
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	d.audio.output = mode
	return nil
}

type engine struct {
	player  playback
	output  string
	stream  *pipeline
	fx      Effects
	offset  float64
	pending string
	id      int
}

func (e *engine) close() {
	if e.player != nil {
		e.player.Close()
		e.player = nil
		e.stream = nil
		e.offset = 0
		e.pending = ""
	}
}
func seconds(value float64) time.Duration { return time.Duration(value * float64(time.Second)) }

// A negative duration asks WebKit to handle formats outside MyGo's decoders.
func (d *Desktop) Load(file string, id int, position, volume float64) (float64, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if id < d.audio.id {
		return 0, nil
	}
	d.audio.close()
	d.audio.id = id
	if file == "" {
		return 0, nil
	}
	item, ok := d.service.media[file]
	if !ok {
		return 0, errors.New("无效的音频文件名")
	}
	t, err := openTrack(item)
	if err != nil {
		return -1, nil
	}
	return d.startTrack(t, id, position, volume), nil
}

// SwitchBacking keeps the queue identity and uses the device cursor rather
// than the last position polled by the UI. Open the new track before closing.
func (d *Desktop) SwitchBacking(file string, id int, backing bool) error {
	d.mu.Lock()
	defer d.mu.Unlock()
	item, ok := d.service.media[file]
	p := d.audio.stream
	if !ok || p == nil || d.audio.id != id {
		return errors.New("当前歌曲已更换")
	}
	if backing {
		path, err := backingPath(item.path)
		if err != nil {
			return err
		}
		item.path = path
	}
	t, err := openTrack(item)
	if err != nil {
		return err
	}
	player := d.audio.player
	elapsed := player.Position().Seconds()
	p.mu.Lock()
	current := p.head
	if p.prev != nil && int64(elapsed*float64(p.rate)) < p.prev.start+p.prev.pos {
		current = p.prev
	}
	position := elapsed - float64(current.start)/float64(p.rate)
	p.mu.Unlock()
	if current.name != file {
		t.file.Close()
		return errors.New("当前歌曲已更换")
	}
	playing, volume := player.Playing(), player.Volume()
	d.audio.close()
	d.startTrack(t, id, position, volume)
	if playing {
		return d.audio.player.Play()
	}
	return nil
}

func (d *Desktop) startTrack(t *track, id int, position, volume float64) float64 {
	fx := d.audio.fx
	stream := &pipeline{rate: t.SampleRate(), channels: t.Channels(), head: t, fx: fx, gain: 1, filters: equalizer(t.SampleRate(), fx.Bands)}
	var player playback
	if d.audio.output != "" {
		player = &directPlayer{stream: stream, exclusive: d.audio.output == "exclusive", end: func(err error) {
			if err != nil {
				outputError.Emit(d.main, OutputFailure{id, err.Error()})
				return
			}
			ended.Emit(d.main, id)
		}}
	} else {
		shared := audio.NewPlayer(stream)
		if fx.Speed > 0 {
			shared.SetSpeed(fx.Speed).SetPreservesPitch(fx.Speed != 1)
		}
		shared.OnEnd(func() { ended.Emit(d.main, id) })
		player = sharedPlayer{shared}
	}
	d.audio.stream = stream
	d.audio.player = player
	player.SetVolume(volume)
	if position > 0 && (t.Len() < 0 || position < t.duration()) {
		player.Seek(seconds(position))
	}

	return t.duration()
}
func (d *Desktop) Audio(id int, action string, value float64) (float64, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	p := d.audio.player
	if p == nil || d.audio.id != id {
		return 0, nil
	}
	switch action {
	case "play":
		if err := p.Play(); err != nil {
			return 0, err
		}
	case "pause":
		p.Pause()
	case "volume":
		p.SetVolume(value)
	case "seek":
		p.Seek(seconds(d.audio.offset + value))
	}
	return p.Position().Seconds() - d.audio.offset, nil
}
func (d *Desktop) Publish(title, artist string, elapsed, duration float64, playing bool) {
	if title == "" {
		mygo.NowPlaying.Clear()
		return
	}
	state := mygo.PlaybackPaused
	if playing {
		state = mygo.PlaybackPlaying
	}
	mygo.NowPlaying.Set(mygo.NowPlayingInfo{Title: title, Artist: artist, Position: seconds(elapsed), Duration: seconds(duration), State: state,
		Commands: mygo.MediaPlay | mygo.MediaPause | mygo.MediaPrevious | mygo.MediaNext | mygo.MediaSeek})
}

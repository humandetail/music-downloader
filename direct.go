package main

import (
	"errors"
	"io"
	"runtime"
	"sync/atomic"
	"time"

	"github.com/egoist/mygo/audio"
)

type playback interface {
	Play() error
	Pause()
	Playing() bool
	Close()
	Seek(time.Duration)
	Position() time.Duration
	Volume() float64
	SetVolume(float64)
}

type sharedPlayer struct{ *audio.Player }

func (p sharedPlayer) Play() error {
	p.Player.Play()
	if err := audio.Err(); err != nil {
		p.Pause()
		return err
	}
	return nil
}
func (p sharedPlayer) SetVolume(v float64) { p.Player.SetVolume(v) }

// The desktop lock serializes transport commands. The render worker owns
// the endpoint and its COM apartment until pause, end or close.
type directPlayer struct {
	stream     *pipeline
	exclusive  bool
	end        func(error)
	gain       atomic.Int64
	frame      atomic.Int64
	active     atomic.Bool
	stop, done chan struct{}
}

func (p *directPlayer) Volume() float64     { return float64(p.gain.Load()) / 1e6 }
func (p *directPlayer) SetVolume(v float64) { p.gain.Store(int64(v * 1e6)) }
func (p *directPlayer) Playing() bool       { return p.active.Load() }
func (p *directPlayer) Position() time.Duration {
	return seconds(float64(p.frame.Load()) / float64(p.stream.rate))
}
func (p *directPlayer) Pause() {
	if p.done != nil {
		close(p.stop)
		<-p.done
		p.done = nil
	}
}
func (p *directPlayer) Close() { p.Pause(); p.stream.Close() }
func (p *directPlayer) Seek(t time.Duration) {
	playing := p.Playing()
	p.Pause()
	p.frame.Store(int64(t.Seconds()*float64(p.stream.rate) + 0.5))
	if playing {
		if err := p.Play(); err != nil {
			go p.end(err)
		}
	}
}
func (p *directPlayer) Play() error {
	if p.Playing() {
		return nil
	}
	p.Pause()
	if err := p.stream.SetPosition(p.frame.Load()); err != nil {
		return err
	}
	p.stop = make(chan struct{})
	p.done = make(chan struct{})
	ready := make(chan error)
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(p.done)
		sink, err := openSink(p.stream.rate, p.stream.channels, p.exclusive)
		if err != nil {
			ready <- err
			return
		}
		p.active.Store(true)
		ready <- nil
		err = p.render(sink)
		sink.close()
		p.active.Store(false)
		if err != nil {
			if errors.Is(err, io.EOF) {
				err = nil
			}
			go p.end(err)
		}
	}()
	return <-ready
}

type pcmSink interface {
	available() (free, queued int, err error)
	write([]float32) error
	close()
}

func (p *directPlayer) render(sink pcmSink) error {
	channels := p.stream.channels
	buf := make([]float32, channels*p.stream.rate/50)
	written := p.frame.Load()
	var readErr error
	ticker := time.NewTicker(3 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-p.stop:
			return nil
		default:
		}
		free, queued, err := sink.available()
		if err != nil {
			return err
		}
		p.frame.Store(written - int64(queued))
		if readErr != nil && queued == 0 {
			return readErr
		}
		if free == 0 || readErr != nil {
			select {
			case <-p.stop:
				return nil
			case <-ticker.C:
			}
			continue
		}
		var n int
		n, readErr = p.stream.Read(buf[:min(free*channels, len(buf))])
		if n == 0 && readErr == nil {
			return io.ErrNoProgress
		}
		if n > 0 {
			gain := float32(p.Volume())
			for i := range buf[:n] {
				buf[i] *= gain
			}
			if err = sink.write(buf[:n]); err != nil {
				return err
			}
			written += int64(n / channels)
		}
	}
}

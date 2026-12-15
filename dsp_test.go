package main

import (
	"github.com/egoist/mygo/audio"
	"math"
	"os"
	"path/filepath"
	"testing"
)

func toneTrack(t *testing.T, name string, value float32) *track {
	path := filepath.Join(t.TempDir(), name)
	samples := make([]float32, 8000)
	for i := range samples {
		samples[i] = value
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = audio.NewSound(8000, 1, samples).WriteWAV(f); err != nil {
		t.Fatal(err)
	}
	f.Close()
	track, err := openTrack(entry{path: path, song: Song{File: name}})
	if err != nil {
		t.Fatal(err)
	}
	return track
}
func TestJoin(t *testing.T) {
	for _, fade := range []float64{0, 0.25} {
		p := pipeline{head: toneTrack(t, "one.wav", .5), next: toneTrack(t, "two.wav", -.5), gain: 1, rate: 8000, channels: 1, fx: Effects{Fade: fade}}
		buf := make([]float32, 512)
		var all []float32
		for range 40 {
			n, err := p.Read(buf)
			all = append(all, buf[:n]...)
			if err != nil {
				break
			}
		}
		if len(all) != 16000-int(fade*8000) {
			t.Fatal(fade, len(all))
		}
		if fade == 0 && (all[7999] < .49 || all[8000] > -.49) {
			t.Fatal("gap at boundary")
		}
		if fade > 0 && math.Abs(float64(all[7000])) > .01 {
			t.Fatal("incorrect mix")
		}
		p.Close()
	}
}
func TestEQ(t *testing.T) {
	p := pipeline{rate: 44100, channels: 1, gain: 1, filters: equalizer(44100, []float64{0, 0, 0, 0, 0, 6})}
	samples := make([]float32, 4096)
	for i := range samples {
		samples[i] = .1 * float32(math.Sin(float64(i)*2*math.Pi*1000/44100))
	}
	p.process(samples)
	p.measure(samples, 0)
	peak := float32(0)
	for _, v := range samples {
		peak = max(v, peak)
	}
	if peak < .19 || peak > .21 || p.spectrum[0].bars[5] < .8 {
		t.Fatal(peak, p.spectrum[0])
	}
}

func TestMeteringIsOptional(t *testing.T) {
	p := pipeline{head: toneTrack(t, "meter.wav", .4), channels: 1, rate: 8000, gain: 1}
	defer p.Close()
	samples := make([]float32, 512)
	if _, err := p.Read(samples); err != nil || p.sequence != 0 {
		t.Fatal(err, p.sequence)
	}
	p.metering = true
	if _, err := p.Read(samples); err != nil || p.sequence != 1 {
		t.Fatal(err, p.sequence)
	}
	if math.Abs(float64(samples[0])-.4) > .001 {
		t.Fatal("meter altered audio")
	}
}

func TestStereoEffects(t *testing.T) {
	buf := []float32{.5, .5, .25, -.25}
	widenStereo(buf)
	if [4]float32(buf) != ([4]float32{.4, .4, .25, -.25}) {
		t.Fatal(buf)
	}
}

func TestMonoIgnoresStereoEffects(t *testing.T) {
	p := pipeline{head: toneTrack(t, "mono.wav", .5), rate: 8000, channels: 1, gain: 1, fx: Effects{Widen: true}}
	defer p.Close()
	buf := make([]float32, 512)
	if n, err := p.Read(buf); err != nil || n != len(buf) || math.Abs(float64(buf[0])-.5) > .001 {
		t.Fatalf("mono: n=%d err=%v sample=%f", n, err, buf[0])
	}
}

func TestEQPeakCompression(t *testing.T) {
	p := pipeline{channels: 1, rate: 44100, gain: 1, filters: []filter{{b0: 2}}}
	buf := []float32{.25, .5, .75, -.75}
	p.process(buf)
	if buf[0] != .5 || buf[1] <= .85 || buf[1] >= buf[2] || buf[2] >= 1 || buf[3] != -buf[2] {
		t.Fatal(buf)
	}
}

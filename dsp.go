package main

import (
	"io"
	"math"
	"os"
	"sync"

	"github.com/egoist/mygo/audio"
)

type Effects struct {
	Widen     bool      `json:"widen"`
	Bands     []float64 `json:"bands"`
	Normalize bool      `json:"normalize"`
	Speed     float64   `json:"speed"`
	Fade      float64   `json:"fade"`
}

var centers = [10]float64{31, 62, 125, 250, 500, 1000, 2000, 4000, 8000, 16000}

type filter struct {
	b0, b1, b2, a1, a2 float64
	z1, z2             [2]float64
}

func equalizer(rate int, bands []float64) []filter {
	filters := []filter{}
	for i, hz := range centers {
		if i >= len(bands) || bands[i] == 0 || hz >= float64(rate)/2 {
			continue
		}
		w := 2 * math.Pi * hz / float64(rate)
		gain := math.Pow(10, bands[i]/40)
		alpha := math.Sin(w) / (2 * 1.4)
		a0 := 1 + alpha/gain
		b1 := -2 * math.Cos(w) / a0
		filters = append(filters, filter{b0: (1 + alpha*gain) / a0, b1: b1, b2: (1 - alpha*gain) / a0, a1: b1, a2: (1 - alpha/gain) / a0})
	}
	return filters
}

type track struct {
	audio.Decoder
	file       *os.File
	name       string
	start, pos int64
}

func openTrack(item entry) (*track, error) {
	file, err := os.Open(item.path)
	if err != nil {
		return nil, err
	}
	decoder, _, err := audio.NewDecoder(file)
	if err != nil {
		file.Close()
		return nil, err
	}
	return &track{Decoder: decoder, file: file, name: item.song.File}, nil
}
func (t *track) duration() float64 { return float64(max(t.Len(), 0)) / float64(t.SampleRate()) }

// Keep one continuous PCM timeline for adjacent tracks with the same format.
// The decoder is up to a second ahead of the device. Retain the prior file
// until its last frame has actually been heard, so seeking stays accurate.
type pipeline struct {
	mu               sync.Mutex
	rate, channels   int
	prev, head, next *track
	fx               Effects
	filters          []filter
	mix              []float32
	gain             float64
	metering         bool
	spectrum         [128]meter
	sequence         int
}
type meter struct {
	frame int64
	bars  [10]float64
}

func (p *pipeline) Channels() int   { return p.channels }
func (p *pipeline) SampleRate() int { return p.rate }
func (p *pipeline) Len() int64      { return -1 }
func (p *pipeline) Close() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	for _, t := range []*track{p.prev, p.head, p.next} {
		if t != nil {
			t.file.Close()
		}
	}
	return nil
}
func (p *pipeline) SetPosition(frame int64) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.prev != nil && frame < p.prev.start+p.prev.pos {
		p.next = p.head
		p.head = p.prev
		p.prev = nil
	}
	if p.next != nil && p.next.pos > 0 {
		if err := p.next.SetPosition(0); err != nil {
			return err
		}
		p.next.pos = 0
	}
	p.filters = equalizer(p.rate, p.fx.Bands)
	p.spectrum = [128]meter{}
	p.head.pos = max(0, frame-p.head.start)
	return p.head.SetPosition(p.head.pos)
}
func (p *pipeline) Read(buf []float32) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	head := p.head
	n, err := head.Read(buf)
	start := head.start + head.pos
	frames := int64(n / p.channels)
	if p.next != nil {
		fade := min(int64(p.fx.Fade*float64(p.rate)), head.Len()/2, p.next.Len()/2)
		if fade > 0 && head.pos+frames > head.Len()-fade {
			offset := max(0, head.Len()-fade-head.pos) * int64(p.channels)
			needed := n - int(offset)
			if cap(p.mix) < needed {
				p.mix = make([]float32, needed)
			}
			count, readErr := p.next.Read(p.mix[:needed])
			if readErr != nil && count == 0 {
				p.next.file.Close()
				p.next = nil
			} else {
				for i, x := range p.mix[:count] {
					ratio := min(1, float32(p.next.pos+int64(i/p.channels))/float32(fade))
					k := int(offset) + i
					buf[k] = buf[k]*(1-ratio) + x*ratio
				}
				p.next.pos += int64(count / p.channels)
			}
		}
	}
	head.pos += frames
	if p.next != nil && (err == io.EOF || head.pos >= head.Len()) {
		p.prev = head
		p.head = p.next
		p.next = nil
		p.head.start = head.start + head.pos - p.head.pos
		err = nil
		if n == 0 {
			n, err = p.head.Read(buf)
			p.head.pos += int64(n / p.channels)
		}
	}
	if n > 0 {
		samples := buf[:n]
		if p.channels == 2 && p.fx.Widen {
			widenStereo(samples)
		}
		if len(p.filters) > 0 || p.fx.Normalize || p.gain != 1 {
			p.process(samples)
		}
		if p.metering {
			p.measure(samples, start)
		}
	}
	return n, err
}

// Attenuate the shared signal while keeping stereo differences intact.
func widenStereo(samples []float32) {
	for i := 0; i+1 < len(samples); i += 2 {
		center := (samples[i] + samples[i+1]) * .1
		samples[i] -= center
		samples[i+1] -= center
	}
}

func (p *pipeline) process(samples []float32) {
	var power float64
	for i, v := range samples {
		ch := i % p.channels
		x := float64(v)
		if ch < 2 {
			for j := range p.filters {
				f := &p.filters[j]
				y := f.b0*x + f.z1[ch]
				f.z1[ch] = f.b1*x - f.a1*y + f.z2[ch]
				f.z2[ch] = f.b2*x - f.a2*y
				x = y
			}
		}
		power += x * x
		samples[i] = float32(x)
	}
	target := 1.0
	if p.fx.Normalize {
		rms := math.Sqrt(power / float64(len(samples)))
		target = p.gain
		if rms > .008 {
			target = max(.25, min(2, .14/rms))
		}
	}
	// Smooth gain makes loudness changes continuous across buffer boundaries.
	step := (target - p.gain) * min(1, float64(len(samples))/float64(p.rate*p.channels)*2)
	for i, x := range samples {
		gain := p.gain + step*float64(i)/float64(len(samples))
		level := float64(x) * gain
		// Round off EQ peaks above -1.4 dBFS without changing quieter samples.
		if len(p.filters) > 0 && math.Abs(level) > .85 {
			excess := math.Abs(level) - .85
			level = math.Copysign(.85+.15*excess/(.15+excess), level)
		}
		samples[i] = float32(max(-1, min(1, level)))
	}
	p.gain += step
	if !p.fx.Normalize && math.Abs(p.gain-1) < .0001 {
		p.gain = 1
	}
}
func (p *pipeline) measure(samples []float32, start int64) {
	meter := &p.spectrum[p.sequence%len(p.spectrum)]
	p.sequence++
	meter.frame = start
	for j, hz := range centers {
		coeff := 2 * math.Cos(2*math.Pi*hz/float64(p.rate))
		var a, b float64
		for i := 0; i < len(samples); i += p.channels {
			a, b = float64(samples[i])+coeff*a-b, a
		}
		energy := math.Sqrt(max(0, a*a+b*b-coeff*a*b)) / float64(len(samples)/p.channels)
		meter.bars[j] = min(1, math.Log1p(180*energy)/3)
	}
}
func (d *Desktop) Effects(settings Effects) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.audio.fx = settings
	if p := d.audio.stream; p != nil {
		p.mu.Lock()
		p.fx = settings
		p.filters = equalizer(p.rate, settings.Bands)
		p.mu.Unlock()
		if shared, ok := d.audio.player.(sharedPlayer); ok {
			shared.SetSpeed(settings.Speed).SetPreservesPitch(settings.Speed != 1)
		}
	}
}
func (d *Desktop) Prepare(id int, file string) {
	d.mu.Lock()
	item, ok := d.service.media[file]
	p := d.audio.stream
	if d.audio.id != id || p == nil {
		d.mu.Unlock()
		return
	}
	d.audio.pending = file
	d.mu.Unlock()
	var next *track
	if ok {
		t, err := openTrack(item)
		if err == nil {
			if t.SampleRate() == p.rate && t.Channels() == p.channels && t.Len() > 0 {
				next = t
			} else {
				t.file.Close()
			}
		}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	p.mu.Lock()
	defer p.mu.Unlock()
	if d.audio.stream != p || d.audio.pending != file || p.prev != nil || p.head.Len() <= 0 {
		if next != nil {
			next.file.Close()
		}
		return
	}
	if p.next != nil {
		p.next.file.Close()
	}
	p.next = next
}

type Cursor struct {
	File     string    `json:"file"`
	Position float64   `json:"position"`
	Duration float64   `json:"duration"`
	Bars     []float64 `json:"bars"`
}

func (d *Desktop) Cursor(id int, metering bool) *Cursor {
	d.mu.Lock()
	defer d.mu.Unlock()
	p := d.audio.stream
	if p == nil || id != d.audio.id {
		return nil
	}
	elapsed := d.audio.player.Position().Seconds()
	frame := int64(elapsed * float64(p.rate))
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.prev != nil && frame >= p.prev.start+p.prev.pos {
		p.prev.file.Close()
		p.prev = nil
	}
	t := p.head
	if p.prev != nil {
		t = p.prev
	}
	d.audio.offset = float64(t.start) / float64(p.rate)
	p.metering = metering
	cursor := &Cursor{t.name, elapsed - d.audio.offset, t.duration(), []float64{}}
	if !metering {
		return cursor
	}
	cursor.Bars = make([]float64, 10)
	nearest := int64(-1)
	for _, sample := range p.spectrum {
		if sample.frame <= frame && sample.frame >= nearest {
			nearest = sample.frame
			copy(cursor.Bars, sample.bars[:])
		}
	}
	return cursor
}
func (d *Desktop) Wave(file string) ([]float64, error) {
	d.mu.Lock()
	item, ok := d.service.media[file]
	d.mu.Unlock()
	if !ok {
		return nil, os.ErrNotExist
	}
	t, err := openTrack(item)
	if err != nil {
		return nil, err
	}
	defer t.file.Close()
	peaks := make([]float64, 160)
	samples := make([]float32, 2048*t.Channels())
	for i := range peaks {
		if err = t.SetPosition(t.Len() * int64(i) / int64(len(peaks))); err != nil {
			return nil, err
		}
		n, err := t.Read(samples)
		if err != nil && err != io.EOF {
			return nil, err
		}
		for _, x := range samples[:n] {
			peaks[i] = max(peaks[i], math.Abs(float64(x)))
		}
	}
	return peaks, nil
}

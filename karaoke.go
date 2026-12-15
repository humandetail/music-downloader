package main

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"sync/atomic"
)

//go:embed scripts/karaoke.py
var separateScript string

type separation struct {
	path     string
	cancel   context.CancelFunc
	done     chan struct{}
	progress atomic.Int32
	err      error
}

func backingPath(source string) (string, error) {
	info, err := os.Stat(source)
	if err != nil {
		return "", err
	}
	root, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	key := sha256.Sum256([]byte(fmt.Sprintf("%s:%d:%d", source, info.Size(), info.ModTime().UnixNano())))
	return filepath.Join(root, "app.shengyu.player", "inst-hq3", fmt.Sprintf("%x.wav", key)), nil
}

// Karaoke starts one job or reports its progress. The decoder and model run
// outside the playback lock. Only a completed WAV is visible to SwitchBacking.
func (d *Desktop) Karaoke(file string) (int, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	item, ok := d.service.media[file]
	if !ok {
		return 0, os.ErrNotExist
	}
	path, err := backingPath(item.path)
	if err != nil {
		return 0, err
	}
	if job := d.separation; job != nil {
		select {
		case <-job.done:
			d.separation = nil
			if job.path == path && job.err != nil {
				return 0, job.err
			}
		default:
			if job.path != path {
				return 0, errors.New("另一首歌正在生成伴奏")
			}
			return int(job.progress.Load()), nil
		}
	}
	if _, err = os.Stat(path); err == nil {
		return 100, nil
	} else if !os.IsNotExist(err) {
		return 0, err
	}
	ctx, cancel := context.WithCancel(context.Background())
	job := &separation{path: path, cancel: cancel, done: make(chan struct{})}
	d.separation = job
	go func() {
		defer close(job.done)
		defer cancel()
		job.err = job.generate(ctx, item)
	}()
	return 0, nil
}

func (d *Desktop) CancelKaraoke() {
	d.mu.Lock()
	job := d.separation
	d.separation = nil
	d.mu.Unlock()
	if job != nil {
		job.cancel()
		<-job.done
	}
}

func (job *separation) generate(ctx context.Context, item entry) error {
	root, err := os.UserConfigDir()
	if err != nil {
		return err
	}
	dir := filepath.Join(root, "app.shengyu.player", "karaoke")
	python := filepath.Join(dir, "runner", "bin", "python")
	if runtime.GOOS == "windows" {
		python = filepath.Join(dir, "runner", "Scripts", "python.exe")
	}
	model := filepath.Join(dir, "inst-hq3.onnx")
	for _, file := range []string{python, model} {
		if _, err := os.Stat(file); err != nil {
			return errors.New("请先安装本地 K 歌模型和运行环境，详见 README")
		}
	}
	cache := filepath.Dir(job.path)
	if err = os.MkdirAll(cache, 0700); err != nil {
		return err
	}
	work, err := os.MkdirTemp(cache, "job-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(work)
	t, err := openTrack(item)
	if err != nil {
		return err
	}
	defer t.file.Close()
	source := filepath.Join(work, "source.pcm")
	output := filepath.Join(work, "backing.wav")
	if err = decodePCM(ctx, t, source); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, python, "-I", "-c", separateScript, model, source, output, strconv.Itoa(t.SampleRate()), strconv.Itoa(t.Channels()))
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err = cmd.Start(); err != nil {
		return err
	}
	lines := bufio.NewScanner(pipe)
	for lines.Scan() {
		if n, err := strconv.Atoi(lines.Text()); err == nil {
			job.progress.Store(int32(n))
		}
	}
	if err = cmd.Wait(); err != nil {
		return fmt.Errorf("伴奏生成失败 %w %s", err, stderr.String())
	}
	if err = ctx.Err(); err != nil {
		return err
	}
	return os.Rename(output, job.path)
}

func decodePCM(ctx context.Context, t *track, path string) error {
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	defer f.Close()
	buf := make([]float32, 8192*t.Channels())
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := t.Read(buf)
		if n > 0 {
			if writeErr := binary.Write(f, binary.LittleEndian, buf[:n]); writeErr != nil {
				return writeErr
			}
		}
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		if n == 0 {
			return io.ErrNoProgress
		}
	}
}

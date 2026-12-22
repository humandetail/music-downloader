package main

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

// Release builds set both values in CI. Local builds can check but cannot install.
var currentTag = "v1.4.0"
var updatePublicKey string
var updateProgress = mygo.NewEvent[int]("updateProgress")

const repository = "humandetail/music-downloader"
const maxPackage = 512 << 20

var stableTag = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

type Release struct {
	Tag   string `json:"tag_name"`
	Notes string `json:"body"`
}

func newer(tag, current string) bool {
	if !stableTag.MatchString(tag) || !stableTag.MatchString(current) {
		return false
	}
	parts := strings.Split(current[1:], ".")
	for i, n := range strings.Split(tag[1:], ".") {
		if len(n) != len(parts[i]) {
			return len(n) > len(parts[i])
		}
		if n != parts[i] {
			return n > parts[i]
		}
	}
	return false
}

func fetchUpdate(url string, timeout time.Duration) (*http.Response, error) {
	client := http.Client{Timeout: timeout}
	resp, err := client.Get(url)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != http.StatusOK {
		resp.Body.Close()
		return nil, fmt.Errorf("GitHub 返回 %s", resp.Status)
	}
	return resp, nil
}

func readUpdate(url string, limit int64) ([]byte, error) {
	resp, err := fetchUpdate(url, 20*time.Second)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if int64(len(b)) > limit {
		return nil, errors.New("更新信息过大")
	}
	return b, err
}

func (d *Desktop) CheckUpdate() (Release, error) {
	b, err := readUpdate("https://api.github.com/repos/"+repository+"/releases/latest", 2<<20)
	if err != nil {
		return Release{}, err
	}
	var r Release
	if err = json.Unmarshal(b, &r); err != nil || !stableTag.MatchString(r.Tag) {
		return Release{}, errors.New("无法识别发布版本")
	}
	if !newer(r.Tag, currentTag) {
		return Release{}, nil
	}
	return r, nil
}

func signedDigest(key string, manifest, sig []byte, name string) ([]byte, error) {
	der, err := base64.StdEncoding.DecodeString(key)
	if err != nil {
		return nil, err
	}
	parsed, err := x509.ParsePKIXPublicKey(der)
	if err != nil {
		return nil, err
	}
	pub, ok := parsed.(ed25519.PublicKey)
	if !ok || !ed25519.Verify(pub, manifest, sig) {
		return nil, errors.New("更新签名无效")
	}
	for _, line := range strings.Split(string(manifest), "\n") {
		hash, file, ok := strings.Cut(line, "  ")
		if ok && file == name && len(hash) == sha256.Size*2 {
			return hex.DecodeString(hash)
		}
	}
	return nil, errors.New("签名清单中缺少当前平台的安装包")
}

type progressWriter struct {
	total, done int64
	report      func(int)
}

func (p *progressWriter) Write(b []byte) (int, error) {
	if p.total > 0 {
		before := p.done * 100 / p.total
		p.done += int64(len(b))
		if percent := p.done * 100 / p.total; percent != before {
			p.report(int(percent))
		}
	}
	return len(b), nil
}

func downloadUpdate(url, path string, digest []byte, report func(int)) error {
	resp, err := fetchUpdate(url, 10*time.Minute)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	hash := sha256.New()
	progress := &progressWriter{total: resp.ContentLength, report: report}
	n, err := io.Copy(io.MultiWriter(f, hash, progress), io.LimitReader(resp.Body, maxPackage+1))
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if n > maxPackage || !bytes.Equal(hash.Sum(nil), digest) {
		return errors.New("安装包校验失败")
	}
	return nil
}

func (d *Desktop) InstallUpdate(tag string) error {
	if !newer(tag, currentTag) {
		return errors.New("无效的更新版本")
	}
	if updatePublicKey == "" {
		return errors.New("当前构建未配置更新公钥，请手动安装正式版")
	}
	if !d.updating.CompareAndSwap(false, true) {
		return errors.New("更新正在进行")
	}
	err := d.prepareUpdate(tag)
	if err != nil {
		d.updating.Store(false)
		return err
	}
	mygo.RunOnMain(func() { mygo.App.Quit() })
	return nil
}

func (d *Desktop) prepareUpdate(tag string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	target, err := updateTarget(exe)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp(filepath.Dir(target), ".shengyu-update-")
	if err != nil {
		return fmt.Errorf("无法写入应用目录，请将应用移到可写目录后重试：%w", err)
	}
	started := false
	defer func() {
		if !started {
			os.RemoveAll(dir)
		}
	}()
	platform := map[string]string{"windows/amd64": "Windows-x64", "darwin/arm64": "macOS-arm64", "darwin/amd64": "macOS-x86_64"}[runtime.GOOS+"/"+runtime.GOARCH]
	name := "Shengyu-" + tag + "-" + platform + ".zip"
	base := "https://github.com/" + repository + "/releases/download/" + tag + "/"
	manifest, err := readUpdate(base+"SHA256SUMS.txt", 4096)
	if err != nil {
		return err
	}
	sig, err := readUpdate(base+"SHA256SUMS.txt.sig", ed25519.SignatureSize)
	if err != nil {
		return err
	}
	digest, err := signedDigest(updatePublicKey, manifest, sig, name)
	if err != nil {
		return err
	}
	archive := filepath.Join(dir, "update.zip")
	if err = downloadUpdate(base+name, archive, digest, func(n int) { updateProgress.Emit(d.main, n) }); err != nil {
		return err
	}
	if err = stageUpdate(archive, dir); err != nil {
		return err
	}
	if err = startReplacement(dir, target, strconv.Itoa(os.Getpid())); err != nil {
		return err
	}
	started = true
	return nil
}

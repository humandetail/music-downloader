package main

import (
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestNewer(t *testing.T) {
	for tag, want := range map[string]bool{"v1.10.0": true, "v2.0.0": true, "v1.2.4": true, "v1.2.3": false, "v0.9.9": false, "v1.2.4-rc1": false, "v01.2.4": false, "v2.0.0/../": false} {
		if newer(tag, "v1.2.3") != want {
			t.Error(tag)
		}
	}
}

func TestUpdateSignature(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	key := base64.StdEncoding.EncodeToString(der)
	const name = "Shengyu-v1.3.0-Windows-x64.zip"
	digest := sha256.Sum256([]byte("archive"))
	manifest := fmt.Appendf(nil, "%x  other.zip\n%x  %s\n", digest, digest, name)
	sig := ed25519.Sign(priv, manifest)
	got, err := signedDigest(key, manifest, sig, name)
	if err != nil || string(got) != string(digest[:]) {
		t.Fatal(got, err)
	}
	if _, err = signedDigest(key, manifest, sig, "older.zip"); err == nil {
		t.Fatal("accepted wrong package")
	}
	manifest[0] ^= 1
	if _, err = signedDigest(key, manifest, sig, name); err == nil {
		t.Fatal("accepted changed manifest")
	}
}

func TestUpdateDownload(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fmt.Fprint(w, "archive") }))
	defer server.Close()
	digest := sha256.Sum256([]byte("archive"))
	var progress int
	download := func() error {
		return downloadUpdate(server.URL, filepath.Join(t.TempDir(), "update.zip"), digest[:], func(n int) { progress = n })
	}
	if err := download(); err != nil || progress != 100 {
		t.Fatal(progress, err)
	}
	digest[0] ^= 1
	if download() == nil {
		t.Fatal("accepted corrupt archive")
	}
}

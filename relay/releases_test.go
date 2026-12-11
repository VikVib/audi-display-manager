package main

import (
	"context"
	"crypto/sha256"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
)

type updateResponse func(*http.Request) (*http.Response, error)

func (f updateResponse) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

func TestWindowsUpdateInstaller(t *testing.T) {
	if !newerVersion("v1.0.10", appVersion) || newerVersion("v1.0.1", appVersion) || newerVersion("v1.0.3-rc.1", appVersion) || newerVersion(appVersion, appVersion) {
		t.Fatal("incorrect stable release ordering")
	}
	t.Setenv("LOCALAPPDATA", t.TempDir())
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	payload := "MZ simulated installer"
	release := updateRelease{Tag: "v1.0.3", Assets: []updateAsset{{Name: installerAsset, URL: "https://github.com/" + updateRepo + "/releases/download/v1.0.3/" + installerAsset, Digest: fmt.Sprintf("sha256:%x", sha256.Sum256([]byte(payload))), Size: int64(len(payload))}}}
	old := updateClient
	t.Cleanup(func() { updateClient = old })
	updateClient = &http.Client{Transport: updateResponse(func(req *http.Request) (*http.Response, error) {
		if req.URL.String() != release.Assets[0].URL {
			t.Fatalf("unexpected update URL: %v", req.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(payload))}, nil
	})}
	path, err := downloadUpdate(context.Background(), release)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil || string(data) != payload {
		t.Fatalf("installer mismatch: %v", err)
	}
	release.Assets[0].Digest = "sha256:" + strings.Repeat("0", 64)
	if _, err = downloadUpdate(context.Background(), release); err == nil {
		t.Fatal("checksum mismatch was accepted")
	}
	release.Assets[0].URL = "https://example.com/" + installerAsset
	if _, err = release.installer(); err == nil {
		t.Fatal("external installer was accepted")
	}
}

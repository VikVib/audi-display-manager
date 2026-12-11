package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const appVersion = "v1.0.2"
const updateRepo = "VikVib/audi-display-manager"
const installerAsset = "Audi-Display-Manager-Windows-x64-Setup.exe"
const maxInstallerSize = 32 << 20

var releaseTag = regexp.MustCompile(`^v(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

type updateAsset struct {
	Name   string `json:"name"`
	URL    string `json:"browser_download_url"`
	Digest string `json:"digest"`
	Size   int64  `json:"size"`
}

type updateRelease struct {
	Tag        string        `json:"tag_name"`
	Draft      bool          `json:"draft"`
	Prerelease bool          `json:"prerelease"`
	Assets     []updateAsset `json:"assets"`
}

func newerVersion(candidate, current string) bool {
	a, b := releaseTag.FindStringSubmatch(candidate), releaseTag.FindStringSubmatch(current)
	if a == nil || b == nil {
		return false
	}
	for i := 1; i < len(a); i++ {
		x, e1 := strconv.ParseUint(a[i], 10, 32)
		y, e2 := strconv.ParseUint(b[i], 10, 32)
		if e1 != nil || e2 != nil {
			return false
		}
		if x != y {
			return x > y
		}
	}
	return false
}

func (r updateRelease) installer() (updateAsset, error) {
	expected := "https://github.com/" + updateRepo + "/releases/download/" + r.Tag + "/" + installerAsset
	for _, asset := range r.Assets {
		if asset.Name != installerAsset {
			continue
		}
		digest, err := hex.DecodeString(strings.TrimPrefix(asset.Digest, "sha256:"))
		if asset.URL != expected || asset.Size <= 0 || asset.Size > maxInstallerSize ||
			!strings.HasPrefix(asset.Digest, "sha256:") || err != nil || len(digest) != sha256.Size {
			break
		}
		return asset, nil
	}
	return updateAsset{}, errors.New("This release has no verified Windows installer.")
}

var updateClient = &http.Client{Timeout: 45 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
	switch req.URL.Hostname() {
	case "github.com", "api.github.com", "release-assets.githubusercontent.com", "objects.githubusercontent.com":
		if len(via) < 5 && req.URL.Scheme == "https" {
			return nil
		}
	}
	return errors.New("Unrecognized update download location")
}}

func checkUpdate(ctx context.Context) (*updateRelease, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", "https://api.github.com/repos/"+updateRepo+"/releases/latest", nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "Audi-Display-Manager/"+appVersion)
	res, err := updateClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub returned %s", res.Status)
	}
	var release updateRelease
	if err = json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&release); err != nil {
		return nil, err
	}
	if release.Draft || release.Prerelease || !newerVersion(release.Tag, appVersion) {
		return nil, nil
	}
	if _, err = release.installer(); err != nil {
		return nil, err
	}
	return &release, nil
}

func downloadUpdate(ctx context.Context, release updateRelease) (string, error) {
	asset, err := release.installer()
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, "GET", asset.URL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Audi-Display-Manager/"+appVersion)
	res, err := updateClient.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return "", fmt.Errorf("Installer download returned %s", res.Status)
	}
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", err
	}
	location := filepath.Join(cache, "Audi Display Manager", "updates")
	if err = os.MkdirAll(location, 0700); err != nil {
		return "", err
	}
	file, err := os.CreateTemp(location, "setup-*.exe")
	if err != nil {
		return "", err
	}
	path := file.Name()
	success := false
	defer func() {
		if !success {
			_ = os.Remove(path)
		}
	}()
	digest := sha256.New()
	bytes, err := io.Copy(io.MultiWriter(file, digest), io.LimitReader(res.Body, asset.Size+1))
	closeErr := file.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	if bytes != asset.Size || "sha256:"+hex.EncodeToString(digest.Sum(nil)) != strings.ToLower(asset.Digest) {
		return "", errors.New("The installer did not match the GitHub release checksum.")
	}
	success = true
	return path, nil
}

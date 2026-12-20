package main

import (
	"context"
	"crypto/sha256"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	wr "github.com/wailsapp/wails/v2/pkg/runtime"
	"golang.org/x/mod/semver"
)

//go:embed VERSION
var versionFile string
var version = strings.TrimSpace(versionFile)

const repository = "haraknic/Mineute"
const maxAssetSize = 256 << 20

type releaseAsset struct {
	Name, Digest string
	Size         int64
}
type release struct {
	Tag               string `json:"tag_name"`
	Draft, Prerelease bool
	Assets            []releaseAsset
}
type staged struct {
	path, tag string
	asset     releaseAsset
}
type updater struct {
	checks   sync.Mutex
	pending  *staged
	applying bool
}

func assetName(platform, arch string) string {
	switch platform + "/" + arch {
	case "windows/amd64":
		return "Mineute-Setup.exe"
	case "linux/amd64":
		return "Mineute-x86_64.AppImage"
	case "darwin/arm64", "darwin/amd64":
		return "Mineute-macOS.zip"
	}
	return ""
}
func eligible(r release, stream string) bool {
	if r.Draft || !semver.IsValid(r.Tag) || semver.Build(r.Tag) != "" || semver.Canonical(r.Tag) != r.Tag {
		return false
	}
	pre := semver.Prerelease(r.Tag)
	if pre == "" {
		return !r.Prerelease
	}
	family, _, _ := strings.Cut(pre, ".")
	switch family {
	case "-alpha":
		return stream == "alpha"
	case "-beta", "-rc":
		return stream == "beta" || stream == "alpha"
	}
	return false
}
func newest(releases []release, installed, stream, name string) *staged {
	var found *staged
	for _, r := range releases {
		if !eligible(r, stream) || semver.Compare(r.Tag, installed) <= 0 {
			continue
		}
		for _, a := range r.Assets {
			if a.Name == name {
				found = &staged{tag: r.Tag, asset: a}
				installed = r.Tag
				break
			}
		}
	}
	return found
}

func githubGet(ctx context.Context, url string) (io.ReadCloser, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "Mineute/"+version)
	client := http.Client{CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 5 || r.URL.Scheme != "https" || !strings.HasSuffix(r.URL.Hostname(), ".githubusercontent.com") {
			return errors.New("unexpected release redirect")
		}
		return nil
	}}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode != 200 {
		resp.Body.Close()
		return nil, fmt.Errorf("GitHub returned %s", resp.Status)
	}
	return resp.Body, nil
}
func verifiedCopy(dst io.Writer, src io.Reader, asset releaseAsset) error {
	if asset.Size < 1 || asset.Size > maxAssetSize {
		return errors.New("invalid release file size")
	}
	hash := sha256.New()
	n, err := io.Copy(io.MultiWriter(hash, dst), io.LimitReader(src, asset.Size+1))
	if err != nil {
		return err
	}
	if n != asset.Size || fmt.Sprintf("sha256:%x", hash.Sum(nil)) != asset.Digest {
		return errors.New("release integrity check failed")
	}
	return nil
}
func (s *staged) verify() error {
	info, e := os.Lstat(s.path)
	if e != nil {
		return e
	}
	if !info.Mode().IsRegular() {
		return errors.New("unexpected update file")
	}
	f, e := os.Open(s.path)
	if e != nil {
		return e
	}
	defer f.Close()
	return verifiedCopy(io.Discard, f, s.asset)
}
func (s *staged) download(ctx context.Context) error {
	root, e := os.UserCacheDir()
	if e != nil {
		return e
	}
	dir := filepath.Join(root, "Mineute", "updates", s.tag)
	if e = os.MkdirAll(dir, 0700); e != nil {
		return e
	}
	s.path = filepath.Join(dir, s.asset.Name)
	if s.verify() == nil {
		return nil
	}
	if !strings.HasPrefix(s.asset.Digest, "sha256:") || len(s.asset.Digest) != 71 {
		return errors.New("missing GitHub release checksum")
	}
	body, e := githubGet(ctx, "https://github.com/"+repository+"/releases/download/"+s.tag+"/"+s.asset.Name)
	if e != nil {
		return e
	}
	defer body.Close()
	tmp, e := os.CreateTemp(dir, "partial-*")
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())
	e = verifiedCopy(tmp, body, s.asset)
	closeErr := tmp.Close()
	if e != nil {
		return e
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp.Name(), s.path)
}

// The webview can choose a channel, never an executable path or download URL.
func (a *App) CheckUpdates(stream string) (string, error) {
	if stream != "stable" && stream != "beta" && stream != "alpha" {
		return "", errors.New("unknown release stream")
	}
	a.updates.checks.Lock()
	defer a.updates.checks.Unlock()
	a.mu.Lock()
	if a.updates.applying {
		a.mu.Unlock()
		return "", errors.New("update in progress")
	}
	a.updates.pending = nil
	a.mu.Unlock()
	name := assetName(runtime.GOOS, runtime.GOARCH)
	if name == "" {
		return "", errors.New("no update package for this platform")
	}
	ctx, cancel := context.WithTimeout(a.ctx, 2*time.Minute)
	defer cancel()
	body, e := githubGet(ctx, "https://api.github.com/repos/"+repository+"/releases?per_page=100")
	if e != nil {
		return "", e
	}
	var releases []release
	e = json.NewDecoder(io.LimitReader(body, 8<<20)).Decode(&releases)
	body.Close()
	if e != nil {
		return "", e
	}
	next := newest(releases, version, stream, name)
	if next == nil {
		return "", nil
	}
	if e = next.download(ctx); e != nil {
		return "", e
	}
	a.mu.Lock()
	a.updates.pending = next
	a.mu.Unlock()
	return next.tag, nil
}
func (a *App) ApplyUpdate(tag string) error {
	a.mu.Lock()
	s := a.updates.pending
	if a.live != nil || a.playing || a.updates.applying || s == nil || tag != s.tag {
		a.mu.Unlock()
		return errors.New("Stop hosting and check for updates before restarting")
	}
	a.updates.applying = true
	a.mu.Unlock()
	err := s.verify()
	if err == nil {
		err = installUpdate(s)
	}
	if err != nil {
		a.mu.Lock()
		a.updates.applying = false
		a.mu.Unlock()
		return err
	}
	wr.Quit(a.ctx)
	return nil
}

package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"fmt"
	"golang.org/x/mod/semver"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestStreams(t *testing.T) {
	if !semver.IsValid(version) {
		t.Fatal(version)
	}
	name := assetName("windows", "amd64")
	var releases []release
	for _, tag := range []string{"v1.1.0-alpha.10", "v1.1.0-alpha.9", "v1.0.1-beta.1", "v1.0.0", "v0.9.0", "../../etc", "v2.0.0-dev.1"} {
		releases = append(releases, release{Tag: tag, Prerelease: semver.Prerelease(tag) != "", Assets: []releaseAsset{{Name: name}}})
	}
	releases = append(releases, release{Tag: "v3.0.0", Draft: true, Assets: []releaseAsset{{Name: name}}}, release{Tag: "v2.0.0", Assets: []releaseAsset{{Name: "elsewhere"}}})
	for channel, expected := range map[string]string{"stable": "v1.0.0", "beta": "v1.0.1-beta.1", "alpha": "v1.1.0-alpha.10"} {
		got := newest(releases, "v0.9.0", channel, name)
		if got == nil || got.tag != expected {
			t.Fatal(channel, got)
		}
		if newest(releases, expected, channel, name) != nil {
			t.Fatal("attempted reinstall or downgrade")
		}
	}
}
func TestIntegrityAndSessionGuard(t *testing.T) {
	original := []byte("verified package")
	a := releaseAsset{Name: "Mineute-Setup.exe", Size: int64(len(original)), Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(original))}
	for _, bad := range [][]byte{original[1:], append(bytes.Clone(original), 0), bytes.Repeat([]byte{'x'}, len(original))} {
		if verifiedCopy(io.Discard, bytes.NewReader(bad), a) == nil {
			t.Fatal("accepted invalid package")
		}
	}
	s := &staged{asset: a, path: filepath.Join(t.TempDir(), "test"), tag: "v1.0.0"}
	if e := os.WriteFile(s.path, original, 0600); e != nil {
		t.Fatal(e)
	}
	if e := s.verify(); e != nil {
		t.Fatal(e)
	}
	app := &App{live: &session{}, updates: updater{pending: s}}
	if app.ApplyUpdate(s.tag) == nil || app.updates.applying {
		t.Fatal("applied while hosting")
	}
	app.live = nil
	if app.ApplyUpdate("wrong") == nil {
		t.Fatal("wrong tag")
	}
	if e := os.WriteFile(s.path, []byte("changed"), 0600); e != nil {
		t.Fatal(e)
	}
	if app.ApplyUpdate(s.tag) == nil || app.updates.applying {
		t.Fatal("did not recheck staged file")
	}
}

type releaseServer func(*http.Request) (*http.Response, error)

func (f releaseServer) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestDownloadAndReuse(t *testing.T) {
	cache := t.TempDir()
	for _, key := range []string{"HOME", "LocalAppData", "XDG_CACHE_HOME"} {
		t.Setenv(key, cache)
	}
	pkg := assetName(runtime.GOOS, runtime.GOARCH)
	if pkg == "" {
		t.Skip("unsupported release platform")
	}
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	const data = "test asset"
	tag := "v9999.0.0-beta.2"
	downloads := 0
	http.DefaultTransport = releaseServer(func(r *http.Request) (*http.Response, error) {
		var body string
		switch r.URL.String() {
		case "https://api.github.com/repos/haraknic/Mineute/releases?per_page=100":
			body = fmt.Sprintf(`[{"tag_name":"%s","prerelease":true,"assets":[{"name":"%s","size":%d,"digest":"sha256:%x"}]}]`, tag, pkg, len(data), sha256.Sum256([]byte(data)))
		case "https://github.com/haraknic/Mineute/releases/download/" + tag + "/" + pkg:
			downloads++
			body = data
		default:
			t.Fatalf("unexpected URL %v", r.URL)
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})
	a := App{ctx: context.Background()}
	for _, stream := range []string{"alpha", "beta"} {
		got, err := a.CheckUpdates(stream)
		if err != nil || got != tag {
			t.Fatalf("got %s %v", got, err)
		}
		if err = a.updates.pending.verify(); err != nil {
			t.Fatal(err)
		}
	}
	if downloads != 1 {
		t.Fatalf("%d downloads", downloads)
	}
	if got, e := a.CheckUpdates("stable"); got != "" || e != nil || a.updates.pending != nil {
		t.Fatal("stale stream choice")
	}
}

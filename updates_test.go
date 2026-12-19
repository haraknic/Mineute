package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"golang.org/x/mod/semver"
	"io"
	"os"
	"path/filepath"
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

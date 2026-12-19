package main

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestAppImageSwap(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, "Mineute.AppImage")
	t.Setenv("APPIMAGE", old)
	if e := os.WriteFile(old, []byte("previous"), 0755); e != nil {
		t.Fatal(e)
	}
	payload := []byte("test package")
	s := staged{path: filepath.Join(dir, "staged"), asset: releaseAsset{Size: int64(len(payload)), Digest: fmt.Sprintf("sha256:%x", sha256.Sum256(payload))}}
	if e := os.WriteFile(s.path, []byte("invalid"), 0600); e != nil {
		t.Fatal(e)
	}
	if installUpdate(&s) == nil {
		t.Fatal("accepted wrong package")
	}
	if b, _ := os.ReadFile(old); string(b) != "previous" {
		t.Fatal("old package lost")
	}
	if e := os.WriteFile(s.path, payload, 0600); e != nil {
		t.Fatal(e)
	}
	defer func() { restart = nil }()
	if e := installUpdate(&s); e != nil {
		t.Fatal(e)
	}
	if b, _ := os.ReadFile(old); string(b) != string(payload) || restart == nil || restart.Path != old {
		t.Fatal("incorrect replacement")
	}
}

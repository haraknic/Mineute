//go:build linux || darwin

package main

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

func installUpdate(s *staged) error {
	if runtime.GOOS == "darwin" {
		return updateBundle(s)
	}
	path := os.Getenv("APPIMAGE")
	if !filepath.IsAbs(path) || !strings.EqualFold(filepath.Ext(path), ".AppImage") {
		return errors.New("Run Mineute from the installed AppImage to apply updates")
	}
	info, e := os.Lstat(path)
	if e != nil || !info.Mode().IsRegular() {
		return errors.New("AppImage location unavailable")
	}
	in, e := os.Open(s.path)
	if e != nil {
		return e
	}
	defer in.Close()
	tmp, e := os.CreateTemp(filepath.Dir(path), ".mineute-*")
	if e != nil {
		return e
	}
	defer os.Remove(tmp.Name())
	err := verifiedCopy(tmp, in, s.asset)
	if err == nil {
		err = tmp.Chmod(0755)
	}
	if err == nil {
		err = tmp.Sync()
	}
	closeErr := tmp.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	if e = os.Rename(tmp.Name(), path); e != nil {
		return e
	}
	restart = exec.Command(path)
	return nil
}

func updateBundle(s *staged) error {
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	bundle := filepath.Dir(filepath.Dir(filepath.Dir(exe)))
	if filepath.Base(bundle) != "Mineute.app" || filepath.Join(bundle, "Contents", "MacOS", "Mineute") != exe {
		return errors.New("Run Mineute.app from a writable Applications folder")
	}
	dir, e := os.MkdirTemp(filepath.Dir(bundle), ".Mineute-update-")
	if e != nil {
		return e
	}
	cleanup := true
	defer func() {
		if cleanup {
			os.RemoveAll(dir)
		}
	}()
	if e = exec.Command("/usr/bin/ditto", "-x", "-k", s.path, dir).Run(); e != nil {
		return e
	}
	replacement := filepath.Join(dir, "Mineute.app")
	info, e := os.Lstat(filepath.Join(replacement, "Contents", "MacOS", "Mineute"))
	if e != nil || !info.Mode().IsRegular() || info.Mode()&0111 == 0 {
		return errors.New("invalid application bundle")
	}
	backup := filepath.Join(dir, "previous.app")
	if e = os.Rename(bundle, backup); e != nil {
		return e
	}
	if e = os.Rename(replacement, bundle); e != nil {
		if undo := os.Rename(backup, bundle); undo != nil {
			cleanup = false
			return errors.New("Restore previous.app from " + dir)
		}
		return e
	}
	restart = exec.Command("/usr/bin/open", "-n", bundle)
	return nil
}

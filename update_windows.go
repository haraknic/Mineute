package main

import (
	"errors"
	"fmt"
	"golang.org/x/sys/windows"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Run the installer after the executable unlocks. Only the NSIS installer
// elevates. The restart inherits the original, unelevated user session.
const finishWindowsUpdate = `
$ErrorActionPreference = 'Stop'
$old = Get-Process -Id $env:MINEUTE_PARENT -ErrorAction SilentlyContinue
if ($old -and !$old.WaitForExit(30000)) {exit 1}
try {
  $hash = (Get-FileHash -LiteralPath $env:MINEUTE_PACKAGE -Algorithm SHA256).Hash
  if ($hash -ne $env:MINEUTE_HASH) {throw 'The update checksum changed.'}
  $install = Start-Process -FilePath $env:MINEUTE_PACKAGE -Verb RunAs -ArgumentList @('/S', ('/D=' + $env:MINEUTE_DIR)) -Wait -PassThru
  if ($install.ExitCode -ne 0) {throw 'Mineute installation failed.'}
} catch {
  Add-Type -AssemblyName System.Windows.Forms
  [System.Windows.Forms.MessageBox]::Show($_.Exception.Message, 'Mineute update') | Out-Null
}
Start-Process -FilePath $env:MINEUTE_RESTART -WorkingDirectory $env:MINEUTE_DIR
`

func installUpdate(s *staged) error {
	exe, e := os.Executable()
	if e != nil {
		return e
	}
	dir := filepath.Dir(exe)
	if _, err := os.Stat(filepath.Join(dir, "uninstall.exe")); err != nil || !strings.EqualFold(filepath.Base(exe), "Mineute.exe") {
		return errors.New("Use an installed copy of Mineute to apply updates")
	}
	system, e := windows.GetSystemDirectory()
	if e != nil {
		return e
	}
	cmd := exec.Command(filepath.Join(system, "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", finishWindowsUpdate)
	quiet(cmd)
	cmd.Dir = system
	cmd.Env = append(os.Environ(), "MINEUTE_PARENT="+fmt.Sprint(os.Getpid()), "MINEUTE_HASH="+strings.TrimPrefix(s.asset.Digest, "sha256:"), "MINEUTE_PACKAGE="+s.path, "MINEUTE_DIR="+dir, "MINEUTE_RESTART="+exe)
	return cmd.Start()
}

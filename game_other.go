//go:build !linux && !windows

package main

import (
	"context"
	"errors"
	"os/exec"
)

func quiet(*exec.Cmd)           {}
func audioArgs(string) []string { return nil }
func launch(context.Context, string) (*gameProcess, error) {
	return nil, errors.New("Hosting requires Windows or Linux")
}

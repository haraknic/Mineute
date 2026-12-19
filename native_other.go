//go:build !windows && !linux

package main

import "errors"

func runNative(launchPlayer) error { return errors.New("use the built-in webview") }

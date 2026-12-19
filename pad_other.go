//go:build !windows && (!linux || !cgo)

package main

import "errors"

func openPad() (*virtualPad, error) {
	return nil, errors.New("Virtual gamepad is unavailable on this host")
}

//go:build !windows

package main

import (
	"context"
	"errors"
	"os"
)

const nativeWindowSupported = false

func watchBeamNG() error { return errors.New("Automatic BeamNG startup is available on Windows") }
func followBeamNG(context.Context, uint32, func()) error {
	return errors.New("Automatic BeamNG startup is available on Windows")
}

func runDesktop(context.Context, *displayManager, map[string]*relay) error { return nil }
func uninstallDesktop() error {
	return errors.New("The Windows installer is unavailable on this system")
}

func showDesktopError(string) {}

func scheduleRemoval(path string) error { return os.Remove(path) }

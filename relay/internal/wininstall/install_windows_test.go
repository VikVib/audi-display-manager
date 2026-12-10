//go:build windows

package wininstall

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestShortcutRoundTrip(t *testing.T) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	dir := t.TempDir()
	exe := filepath.Join(dir, Name+".exe")
	if err := os.WriteFile(exe, []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	shortcut := filepath.Join(dir, Name+".lnk")
	if err := createShortcut(shortcut, exe); err != nil {
		t.Fatal(err)
	}
	target, err := shortcutTarget(shortcut)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.EqualFold(target, exe) {
		t.Fatalf("shortcut target = %q", target)
	}
	if err = createShortcut(shortcut, exe); err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "Other.exe")
	if err = createShortcut(shortcut, other); err == nil {
		t.Fatal("overwrote a shortcut belonging to a different target")
	}
}

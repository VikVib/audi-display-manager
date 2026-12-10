//go:build windows

package wininstall

import (
	"archive/zip"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"unsafe"

	"audi-display-manager/internal/carmod"
	"golang.org/x/sys/windows"
)

type shellFileOperation struct {
	window    uintptr
	operation uint32
	from      *uint16
	to        *uint16
	flags     uint16
	aborted   int32
	mappings  uintptr
	title     *uint16
}

const (
	shellDelete        = 3
	shellSilent        = 0x0004
	shellRecycle       = 0x0040
	shellWarnPermanent = 0x4000
)

func RecycleOldAudiCopy(path, keep string) error {
	if path == keep {
		return errors.New("the retained Audi cannot be removed")
	}
	if retained, err := os.Lstat(keep); err != nil || !retained.Mode().IsRegular() {
		return errors.New("the retained Audi archive is unavailable")
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || !filepath.IsAbs(path) {
		return errors.New("Audi archive changed before removal")
	}
	archive, err := zip.OpenReader(path)
	if err != nil {
		return err
	}
	_, valid := fs.Stat(&archive.Reader, carmod.Vehicle+"info.json")
	_, cockpit := fs.Stat(&archive.Reader, carmod.Vehicle+"cockpit/main.html")
	_ = archive.Close()
	if valid != nil || cockpit != nil {
		return errors.New("the file is no longer an Audi E5 archive")
	}
	list, err := windows.UTF16FromString(path)
	if err != nil {
		return err
	}
	list = append(list, 0)
	operation := shellFileOperation{operation: shellDelete, from: &list[0], flags: shellRecycle | shellSilent | shellWarnPermanent}
	invoke := windows.NewLazySystemDLL("shell32.dll").NewProc("SHFileOperationW")
	if err = invoke.Find(); err != nil {
		return err
	}
	result, _, _ := invoke.Call(uintptr(unsafe.Pointer(&operation)))
	if result != 0 || operation.aborted != 0 {
		return fmt.Errorf("Windows could not move %s to the Recycle Bin", filepath.Base(path))
	}
	return nil
}

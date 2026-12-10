//go:build windows

package main

import (
	"errors"
	"syscall"
	"unsafe"
)

func scheduleRemoval(string) error {
	return errors.New("uninstall from Windows Installed apps or the manager's Settings tab")
}

func showDesktopError(message string) {
	body, _ := syscall.UTF16PtrFromString(message)
	title, _ := syscall.UTF16PtrFromString("Audi Display Manager")
	dialog := syscall.NewLazyDLL("user32.dll").NewProc("MessageBoxW")
	_, _, _ = dialog.Call(0, uintptr(unsafe.Pointer(body)), uintptr(unsafe.Pointer(title)), 0x10)
}

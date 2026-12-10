//go:build windows

package wininstall

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
	"unsafe"

	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

var ErrUpdateCanceled = errors.New("installation canceled")

type runningManager struct {
	pid    uint32
	handle windows.Handle
}

func installedProcesses(target string) ([]runningManager, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return nil, err
	}
	defer windows.CloseHandle(snapshot)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	var found []runningManager
	name := filepath.Base(target)
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		if !strings.EqualFold(windows.UTF16ToString(entry.ExeFile[:]), name) {
			continue
		}
		process, openErr := windows.OpenProcess(windows.SYNCHRONIZE|windows.PROCESS_QUERY_LIMITED_INFORMATION, false, entry.ProcessID)
		if openErr != nil {
			continue
		}
		var path [32768]uint16
		length := uint32(len(path))
		if windows.QueryFullProcessImageName(process, 0, &path[0], &length) == nil &&
			strings.EqualFold(windows.UTF16ToString(path[:length]), target) {
			found = append(found, runningManager{entry.ProcessID, process})
		} else {
			_ = windows.CloseHandle(process)
		}
	}
	if !errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		closeProcessHandles(found)
		return nil, err
	}
	return found, nil
}

func closeProcessHandles(processes []runningManager) {
	for _, process := range processes {
		_ = windows.CloseHandle(process.handle)
	}
}

func waitForManagers(processes []runningManager, timeout time.Duration) bool {
	deadline := time.Now().Add(timeout)
	for _, process := range processes {
		remaining := max(0, time.Until(deadline))
		status, err := windows.WaitForSingleObject(process.handle, uint32(remaining.Milliseconds()))
		if err != nil || status != windows.WAIT_OBJECT_0 {
			return false
		}
	}
	return true
}

func closeManagersForUpdate(target string, approve func() bool) error {
	processes, err := installedProcesses(target)
	if err != nil {
		return err
	}
	defer closeProcessHandles(processes)
	if waitForManagers(processes, 650*time.Millisecond) {
		return nil
	}
	active := map[uint32]bool{}
	for _, process := range processes {
		active[process.pid] = true
	}

	var windowsToClose []win.HWND
	callback := windows.NewCallback(func(hwnd uintptr, _ uintptr) uintptr {
		var pid uint32
		window := win.HWND(hwnd)
		win.GetWindowThreadProcessId(window, &pid)
		if active[pid] && win.IsWindowVisible(window) {
			windowsToClose = append(windowsToClose, window)
		}
		return 1
	})
	if err = windows.EnumWindows(callback, nil); err != nil {
		return err
	}
	if len(windowsToClose) > 0 {
		if !approve() {
			return ErrUpdateCanceled
		}
		for _, window := range windowsToClose {
			win.PostMessage(window, win.WM_CLOSE, 0, 0)
		}
	}
	if waitForManagers(processes, 10*time.Second) {
		return nil
	}
	return fmt.Errorf("Audi Display Manager is still running. Close it in Windows Task Manager, then select Install again.")
}

func replaceManagerFile(from, to *uint16) error {
	var err error
	deadline := time.Now().Add(2 * time.Second)
	for {
		err = windows.MoveFileEx(from, to, windows.MOVEFILE_REPLACE_EXISTING|windows.MOVEFILE_WRITE_THROUGH)
		if err == nil {
			return nil
		}
		if time.Now().After(deadline) || (!errors.Is(err, windows.ERROR_ACCESS_DENIED) && !errors.Is(err, windows.ERROR_SHARING_VIOLATION)) {
			return err
		}
		time.Sleep(125 * time.Millisecond)
	}
}

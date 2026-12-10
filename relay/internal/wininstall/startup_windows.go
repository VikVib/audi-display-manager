//go:build windows

package wininstall

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const watcherEvent = `Local\AudiE5.DisplayManager.Watcher.Stop`
const watchArgument = "--watch-beamng"

func AutoStartPreference() bool {
	key, err := registry.OpenKey(registry.CURRENT_USER, uninstallKey, registry.QUERY_VALUE)
	if err != nil {
		return true
	}
	defer key.Close()
	value, _, err := key.GetIntegerValue("StartWithBeamNG")
	return err != nil || value != 0
}

func AutoStartEnabled() bool {
	path, err := shortcutPath(windows.FOLDERID_Startup)
	if err != nil {
		return false
	}
	item, err := os.Lstat(path)
	return err == nil && item.Mode().IsRegular()
}

func SetAutoStart(enabled bool) error {
	app, err := AppPath()
	if err != nil {
		return err
	}
	shortcut, err := shortcutPath(windows.FOLDERID_Startup)
	if err != nil {
		return err
	}

	if enabled {
		if _, err = os.Stat(app); err != nil {
			return err
		}
		if err = createShortcutWithArguments(shortcut, app, watchArgument); err != nil {
			return err
		}
	} else {
		if _, err = os.Lstat(shortcut); err == nil {
			owner, err := shortcutTarget(shortcut)
			if err != nil {
				return err
			}
			if strings.EqualFold(owner, app) {
				if err = os.Remove(shortcut); err != nil {
					return err
				}
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		if err = stopWatcher(); err != nil {
			return err
		}
	}

	key, _, err := registry.CreateKey(registry.CURRENT_USER, uninstallKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	var value uint32
	if enabled {
		value = 1
	}
	if err = key.SetDWordValue("StartWithBeamNG", value); err != nil {
		return err
	}
	if enabled {
		return startWatcher(app)
	}
	return nil
}

func startWatcher(app string) error {
	watch := exec.Command(app, watchArgument)
	if err := watch.Start(); err != nil {
		return err
	}
	return watch.Process.Release()
}

func stopWatcher() error {
	name := windows.StringToUTF16Ptr(watcherEvent)
	handle, err := windows.OpenEvent(windows.EVENT_MODIFY_STATE, false, name)
	if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
		return nil
	}
	if err != nil {
		return err
	}
	err = windows.SetEvent(handle)
	_ = windows.CloseHandle(handle)
	if err != nil {
		return err
	}
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		handle, err = windows.OpenEvent(windows.SYNCHRONIZE, false, name)
		if errors.Is(err, windows.ERROR_FILE_NOT_FOUND) {
			return nil
		}
		if err != nil {
			return err
		}
		_ = windows.CloseHandle(handle)
		time.Sleep(80 * time.Millisecond)
	}
	return fmt.Errorf("the Audi startup watcher did not stop; try again")
}

func WatchBeamNG(exe, relayAddr string) error {
	if !IsInstalledExe(exe) || !AutoStartEnabled() {
		return nil
	}
	name := windows.StringToUTF16Ptr(watcherEvent)
	event, err := windows.CreateEvent(nil, 1, 0, name)
	if event != 0 {
		defer windows.CloseHandle(event)
	}
	if errors.Is(err, windows.ERROR_ALREADY_EXISTS) {
		return nil
	}
	if err != nil {
		return err
	}
	var session uint32
	if err = windows.ProcessIdToSessionId(uint32(os.Getpid()), &session); err != nil {
		return err
	}
	var opened uint32
	for AutoStartEnabled() {
		pid, err := beamNGProcess(session)
		if err == nil {
			if pid == 0 {
				opened = 0
			} else if opened != pid {
				probe, err := net.DialTimeout("tcp4", relayAddr, 150*time.Millisecond)
				if err == nil {
					_ = probe.Close()
					opened = pid
				} else {
					manager := exec.Command(exe, "--follow-beamng", strconv.FormatUint(uint64(pid), 10))
					if err = manager.Start(); err == nil {
						_ = manager.Process.Release()
						opened = pid
					}
				}
			}
		}
		status, err := windows.WaitForSingleObject(event, 1500)
		if err != nil {
			return err
		}
		if status == windows.WAIT_OBJECT_0 {
			return nil
		}
	}
	return nil
}

func beamNGProcess(session uint32) (uint32, error) {
	snapshot, err := windows.CreateToolhelp32Snapshot(windows.TH32CS_SNAPPROCESS, 0)
	if err != nil {
		return 0, err
	}
	defer windows.CloseHandle(snapshot)
	var entry windows.ProcessEntry32
	entry.Size = uint32(unsafe.Sizeof(entry))
	for err = windows.Process32First(snapshot, &entry); err == nil; err = windows.Process32Next(snapshot, &entry) {
		if !strings.EqualFold(windows.UTF16ToString(entry.ExeFile[:]), "BeamNG.drive.x64.exe") {
			continue
		}
		var activeSession uint32
		if windows.ProcessIdToSessionId(entry.ProcessID, &activeSession) == nil && session == activeSession {
			return entry.ProcessID, nil
		}
	}
	if errors.Is(err, windows.ERROR_NO_MORE_FILES) {
		return 0, nil
	}
	return 0, err
}

func FollowBeamNG(ctx context.Context, pid uint32, stop func()) error {
	process, err := windows.OpenProcess(windows.SYNCHRONIZE, false, pid)
	if err != nil {
		return err
	}
	go func() {
		defer windows.CloseHandle(process)
		for ctx.Err() == nil {
			result, err := windows.WaitForSingleObject(process, 500)
			if result == windows.WAIT_OBJECT_0 || err != nil {
				stop()
				return
			}
		}
	}()
	return nil
}

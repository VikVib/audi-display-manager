//go:build windows

package wininstall

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"

	"github.com/go-ole/go-ole"
	"github.com/go-ole/go-ole/oleutil"
	"golang.org/x/sys/windows"
	"golang.org/x/sys/windows/registry"
)

const Name = "Audi Display Manager"
const version = "1.0.2"
const uninstallKey = `Software\Microsoft\Windows\CurrentVersion\Uninstall\AudiDisplayManager`

func AppPath() (string, error) {
	programs, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, windows.KF_FLAG_DEFAULT)
	if err != nil {
		return "", err
	}
	return filepath.Join(programs, "Programs", Name, Name+".exe"), nil
}

func IsInstalledExe(path string) bool {
	app, err := AppPath()
	return err == nil && strings.EqualFold(filepath.Clean(path), app)
}

func shortcutPath(folder *windows.KNOWNFOLDERID) (string, error) {
	path, err := windows.KnownFolderPath(folder, windows.KF_FLAG_DEFAULT)
	if err != nil {
		return "", err
	}
	return filepath.Join(path, Name+".lnk"), nil
}

func createShortcut(path, target string) error {
	return createShortcutWithArguments(path, target, "")
}

func createShortcutWithArguments(path, target, args string) error {
	if _, err := os.Lstat(path); err == nil {
		if owner, readErr := shortcutTarget(path); readErr != nil || !strings.EqualFold(owner, target) {
			return fmt.Errorf("a different shortcut already uses %s", path)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	return withShortcut(path, func(link *ole.IDispatch) error {
		for name, value := range map[string]string{
			"TargetPath":       target,
			"Arguments":        args,
			"WorkingDirectory": filepath.Dir(target),
			"IconLocation":     target + ",0",
			"Description":      Name,
		} {
			result, err := oleutil.PutProperty(link, name, value)
			if result != nil {
				_ = result.Clear()
			}
			if err != nil {
				return err
			}
		}
		value, err := oleutil.CallMethod(link, "Save")
		if value != nil {
			_ = value.Clear()
		}
		return err
	})
}

func withShortcut(path string, fn func(*ole.IDispatch) error) error {
	err := ole.CoInitializeEx(0, ole.COINIT_APARTMENTTHREADED)
	if err != nil {
		if e, ok := err.(*ole.OleError); !ok || e.Code() != 1 {
			return err
		}
	}
	defer ole.CoUninitialize()
	obj, err := oleutil.CreateObject("WScript.Shell")
	if err != nil {
		return err
	}
	defer obj.Release()
	shell, err := obj.QueryInterface(ole.IID_IDispatch)
	if err != nil {
		return err
	}
	defer shell.Release()
	variant, err := oleutil.CallMethod(shell, "CreateShortcut", path)
	if err != nil {
		return err
	}
	defer variant.Clear()
	return fn(variant.ToIDispatch())
}

func shortcutTarget(path string) (string, error) {
	var target string
	err := withShortcut(path, func(link *ole.IDispatch) error {
		value, err := oleutil.GetProperty(link, "TargetPath")
		if err != nil {
			return err
		}
		defer value.Clear()
		target = value.ToString()
		return nil
	})
	return target, err
}

func Install(payload []byte, desktop, autoStart bool, approveClose func() bool) (string, error) {
	target, err := AppPath()
	if err != nil {
		return "", err
	}
	folder := filepath.Dir(target)
	if err = os.MkdirAll(folder, 0755); err != nil {
		return "", err
	}
	file, err := os.CreateTemp(folder, "setup-*.exe")
	if err != nil {
		return "", err
	}
	staged := file.Name()
	defer os.Remove(staged)
	_, err = file.Write(payload)
	closeErr := file.Close()
	if err != nil {
		return "", err
	}
	if closeErr != nil {
		return "", closeErr
	}
	from, err := windows.UTF16PtrFromString(staged)
	if err != nil {
		return "", err
	}
	to, err := windows.UTF16PtrFromString(target)
	if err != nil {
		return "", err
	}
	if err = stopWatcher(); err != nil {
		return "", err
	}
	finished := false
	defer func() {
		if !finished && AutoStartEnabled() {
			_ = startWatcher(target)
		}
	}()
	if err = closeManagersForUpdate(target, approveClose); err != nil {
		return "", err
	}
	if err = replaceManagerFile(from, to); err != nil {
		return "", fmt.Errorf("could not replace %s: %w", target, err)
	}
	if err = register(target, len(payload)); err != nil {
		return target, err
	}
	shortcut, err := shortcutPath(windows.FOLDERID_Programs)
	if err != nil {
		return target, err
	}
	if err = createShortcut(shortcut, target); err != nil {
		return target, err
	}
	if desktop {
		shortcut, err = shortcutPath(windows.FOLDERID_Desktop)
		if err != nil {
			return target, err
		}
		if err = createShortcut(shortcut, target); err != nil {
			return target, err
		}
	}
	if err = SetAutoStart(autoStart); err != nil {
		return target, err
	}
	finished = true
	return target, nil
}

func register(target string, bytes int) error {
	key, _, err := registry.CreateKey(registry.CURRENT_USER, uninstallKey, registry.SET_VALUE)
	if err != nil {
		return err
	}
	defer key.Close()
	args := "\"" + target + "\" --uninstall"
	for name, value := range map[string]string{
		"DisplayName": Name, "DisplayVersion": version, "DisplayIcon": target,
		"InstallLocation": filepath.Dir(target), "UninstallString": args,
	} {
		if err = key.SetStringValue(name, value); err != nil {
			return err
		}
	}
	for name, value := range map[string]uint32{"NoModify": 1, "NoRepair": 1, "EstimatedSize": uint32((bytes + 1023) / 1024)} {
		if err = key.SetDWordValue(name, value); err != nil {
			return err
		}
	}
	return nil
}

func Uninstall(target string) error {
	if !IsInstalledExe(target) {
		return errors.New("this executable was not installed by Audi Display Manager Setup")
	}
	if err := SetAutoStart(false); err != nil {
		return err
	}
	for _, folder := range []*windows.KNOWNFOLDERID{windows.FOLDERID_Desktop, windows.FOLDERID_Programs} {
		path, err := shortcutPath(folder)
		if err != nil {
			return err
		}
		_, err = os.Lstat(path)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		owner, err := shortcutTarget(path)
		if err != nil {
			return err
		}
		if strings.EqualFold(owner, target) {
			if err = os.Remove(path); err != nil {
				return err
			}
		}
	}
	if err := registry.DeleteKey(registry.CURRENT_USER, uninstallKey); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return err
	}
	powershell := filepath.Join(os.Getenv("SystemRoot"), "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
	script := `$ErrorActionPreference = 'Stop'
try { Wait-Process -Id ([int]$env:AUDI_DISPLAY_PARENT_PID) -ErrorAction SilentlyContinue } catch {}
$file = $env:AUDI_DISPLAY_REMOVE_FILE
if ([IO.Path]::IsPathRooted($file) -and [IO.Path]::GetFullPath($file) -ieq $file -and [IO.Path]::GetFileName($file) -ieq 'Audi Display Manager.exe') {
    Remove-Item -LiteralPath $file -Force
    $folder = [IO.Path]::GetDirectoryName($file)
    if (-not (Get-ChildItem -LiteralPath $folder -Force | Select-Object -First 1)) {
        Remove-Item -LiteralPath $folder
    }
}`
	command := exec.Command(powershell, "-NoLogo", "-NoProfile", "-NonInteractive", "-Command", script)
	command.Env = append(os.Environ(), "AUDI_DISPLAY_REMOVE_FILE="+target, "AUDI_DISPLAY_PARENT_PID="+strconv.Itoa(os.Getpid()))
	command.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	if err := command.Start(); err != nil {
		return err
	}
	return command.Process.Release()
}

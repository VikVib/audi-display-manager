//go:build windows

package wininstall

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/sys/windows"
)

func TestUpgradeWaitsForInstalledExecutable(t *testing.T) {
	if os.Getenv("AUDI_TEST_UPDATE_CHILD") == "1" {
		time.Sleep(500 * time.Millisecond)
		return
	}
	source, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	binary, err := os.ReadFile(source)
	if err != nil {
		t.Fatal(err)
	}
	folder := t.TempDir()
	target := filepath.Join(folder, "Audi old manager.exe")
	if err = os.WriteFile(target, binary, 0700); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(target, "-test.run=^TestUpgradeWaitsForInstalledExecutable$")
	cmd.Env = append(os.Environ(), "AUDI_TEST_UPDATE_CHILD=1")
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer cmd.Wait()
	processes, err := installedProcesses(target)
	if err != nil {
		t.Fatal(err)
	}
	if len(processes) != 1 || int(processes[0].pid) != cmd.Process.Pid {
		closeProcessHandles(processes)
		t.Fatalf("did not find the matching installed process: %v", processes)
	}
	closeProcessHandles(processes)
	if err = closeManagersForUpdate(target, func() bool { t.Fatal("unexpected close prompt for an exiting process"); return false }); err != nil {
		t.Fatal(err)
	}
	wanted := []byte("replacement")
	staged := filepath.Join(folder, "staged.exe")
	if err = os.WriteFile(staged, wanted, 0600); err != nil {
		t.Fatal(err)
	}
	from, _ := windows.UTF16PtrFromString(staged)
	to, _ := windows.UTF16PtrFromString(target)
	if err = replaceManagerFile(from, to); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(target)
	if err != nil || !bytes.Equal(got, wanted) {
		t.Fatalf("replacement was not installed: %v", err)
	}
}

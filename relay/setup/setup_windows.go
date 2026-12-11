//go:build windows && setup

package main

import (
	"bytes"
	"compress/gzip"
	_ "embed"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"audi-display-manager/internal/branding"
	"audi-display-manager/internal/carmod"
	"audi-display-manager/internal/wininstall"
	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
	"github.com/lxn/win"
)

//go:embed manager.exe.gz
var installerPayload []byte

func main() {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	branding.SetAppID("AudiE5.DisplayManager.Setup")
	var err error
	if len(os.Args) == 2 && os.Args[1] == "--apply-update" {
		err = applyUpdate()
	} else {
		err = runSetup()
	}
	if err != nil {
		walk.MsgBox(nil, "Audi Display Manager Setup", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
	}
}

func unpackApp() ([]byte, error) {
	archive, err := gzip.NewReader(bytes.NewReader(installerPayload))
	if err != nil {
		return nil, err
	}
	defer archive.Close()
	data, err := io.ReadAll(io.LimitReader(archive, 24*1024*1024))
	if err != nil {
		return nil, err
	}
	if len(data) < 2 || len(data) >= 24*1024*1024 || string(data[:2]) != "MZ" {
		return nil, fmt.Errorf("setup payload is invalid")
	}
	return data, nil
}

func applyUpdate() error {
	payload, err := unpackApp()
	if err != nil {
		return err
	}
	path, err := wininstall.Install(payload, false, wininstall.AutoStartPreference(), func() bool { return true })
	if err != nil {
		return err
	}
	command := exec.Command(path, "--quiet-if-running")
	if err = command.Start(); err != nil {
		return err
	}
	return command.Process.Release()
}

func runSetup() error {
	var window *walk.MainWindow
	var status *walk.Label
	install := branding.Button{Text: "Install", Width: 112, Primary: true, Icon: branding.CarImage()}
	cancel := branding.Button{Text: "Cancel", Width: 94, Click: func() { _ = window.Close() }}
	shortcut := branding.Toggle{Checked: true}
	autoStart := branding.Toggle{Checked: wininstall.AutoStartPreference()}
	openAfter := branding.Toggle{}
	icon := branding.Icon()
	if icon != nil {
		defer icon.Dispose()
	}
	location, err := wininstall.AppPath()
	if err != nil {
		return err
	}
	panel := SolidColorBrush{Color: branding.Panel}
	install.Click = func() {
		install.SetEnabled(false)
		cancel.SetEnabled(false)
		_ = status.SetText("Installing…")
		payload, err := unpackApp()
		var path string
		if err == nil {
			path, err = wininstall.Install(payload, shortcut.Checked, autoStart.Checked, func() bool {
				return walk.MsgBox(window, "Audi Display Manager is open", "Close Audi Display Manager to install the update? Media in the car will disconnect until the manager reopens.",
					walk.MsgBoxYesNo|walk.MsgBoxDefButton2|walk.MsgBoxIconQuestion) == win.IDYES
			})
		}
		install.SetEnabled(true)
		cancel.SetEnabled(true)
		if errors.Is(err, wininstall.ErrUpdateCanceled) {
			_ = status.SetText("")
			return
		}
		if err != nil {
			_ = status.SetText("Installation couldn’t finish")
			walk.MsgBox(window, "Audi Display Manager Setup", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
			return
		}
		offerAudiCleanup(window)
		if openAfter.Checked {
			command := exec.Command(path, "--quiet-if-running")
			if err = command.Start(); err != nil {
				walk.MsgBox(window, "Audi Display Manager Setup", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
			} else {
				_ = command.Process.Release()
			}
		}
		_ = window.Close()
	}
	if err := (MainWindow{
		AssignTo: &window, Title: "Audi Display Manager Setup", Icon: icon,
		Background: SolidColorBrush{Color: branding.Background}, Font: Font{Family: "Segoe UI", PointSize: 11},
		MinSize: Size{Width: 550, Height: 342}, Size: Size{Width: 580, Height: 360},
		Layout: VBox{Margins: Margins{Left: 22, Top: 22, Right: 22, Bottom: 20}, Spacing: 12},
		Children: []Widget{
			Label{Text: "Audi Display Manager", Font: Font{Family: "Segoe UI", PointSize: 21, Bold: true}, TextColor: branding.Text},
			Composite{Background: panel, Layout: VBox{Margins: Margins{Left: 14, Top: 12, Right: 14, Bottom: 12}, Spacing: 7}, Children: []Widget{
				Label{Text: "Install location", TextColor: branding.Text},
				Label{Text: `%LOCALAPPDATA%\Programs\Audi Display Manager`, NoPrefix: true, EllipsisMode: EllipsisPath, TextColor: branding.Muted, ToolTipText: location},
				Composite{Background: panel, Layout: HBox{MarginsZero: true, Spacing: 9}, Children: []Widget{
					shortcut.Widget("Create desktop shortcut"), Label{Text: "Create desktop shortcut", TextColor: branding.Text}, HSpacer{},
				}},
				Composite{Background: panel, Layout: HBox{MarginsZero: true, Spacing: 9}, Children: []Widget{
					autoStart.Widget("Start with BeamNG"), Label{Text: "Start with BeamNG", TextColor: branding.Text}, HSpacer{},
				}},
				Composite{Background: panel, Layout: HBox{MarginsZero: true, Spacing: 9}, Children: []Widget{
					openAfter.Widget("Open after installing"), Label{Text: "Open after installing", TextColor: branding.Text}, HSpacer{},
				}},
			}},
			VSpacer{},
			Composite{Layout: HBox{MarginsZero: true, Spacing: 8}, Children: []Widget{
				Label{AssignTo: &status, Text: "", TextColor: branding.Accent}, HSpacer{},
				cancel.Widget(),
				install.Widget(),
			}},
		},
	}).Create(); err != nil {
		return err
	}
	branding.DarkTitle(window.Handle())
	shortcut.Init()
	autoStart.Init()
	openAfter.Init()
	cancel.Init()
	install.Init()
	window.Run()
	return nil
}

func offerAudiCleanup(owner walk.Form) {
	copies := carmod.Find(carmod.Directories())
	if len(copies) < 2 {
		return
	}
	keep := copies[0].Path
	list := make([]string, 0, len(copies)-1)
	for _, archive := range copies[1:] {
		list = append(list, archive.Path)
	}
	message := "Keep this Audi archive:\n" + keep + "\n\nMove these other Audi E5 archives to the Recycle Bin?\n" + strings.Join(list, "\n")
	if walk.MsgBox(owner, "Older Audi E5 copies", message, walk.MsgBoxYesNo|walk.MsgBoxDefButton2|walk.MsgBoxIconQuestion) != win.IDYES {
		return
	}
	for _, path := range list {
		if err := wininstall.RecycleOldAudiCopy(path, keep); err != nil {
			walk.MsgBox(owner, "Audi archive could not be removed", filepath.Base(path)+"\n"+err.Error(), walk.MsgBoxOK|walk.MsgBoxIconWarning)
		}
	}
}

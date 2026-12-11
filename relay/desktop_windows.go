//go:build windows

package main

import (
	"context"
	"image"
	"image/png"
	"os"
	"os/exec"
	"runtime"
	"time"

	"audi-display-manager/internal/branding"
	"audi-display-manager/internal/wininstall"
	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
	"github.com/lxn/win"
)

const nativeWindowSupported = true

func watchBeamNG() error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return wininstall.WatchBeamNG(exe, address)
}

func followBeamNG(ctx context.Context, pid uint32, stop func()) error {
	return wininstall.FollowBeamNG(ctx, pid, stop)
}

func uninstallDesktop() error {
	path, err := os.Executable()
	if err != nil {
		return err
	}
	if !confirmRemoval(nil) {
		return nil
	}
	return wininstall.Uninstall(path)
}

func confirmRemoval(owner walk.Form) bool {
	return walk.MsgBox(owner, "Uninstall Audi Display Manager",
		"Remove the app and its shortcuts? If you added a Steam launch option, remove it in Steam.",
		walk.MsgBoxYesNo|walk.MsgBoxDefButton2|walk.MsgBoxIconQuestion) == win.IDYES
}

func appButtonIcon(name string) image.Image {
	file, err := managerFiles.Open("ui/icons/" + name + ".png")
	if err != nil {
		return nil
	}
	defer file.Close()
	decoded, err := png.Decode(file)
	if err != nil {
		return nil
	}
	return decoded
}

func runDesktop(ctx context.Context, manager *displayManager, sites map[string]*relay) error {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	branding.SetAppID("AudiE5.DisplayManager")
	var window *walk.MainWindow
	var status, feedback, browserStatus, youtubeStatus, biliStatus *walk.Label
	var appsPage, settingsPage, libraryPage, updatePanel *walk.Composite
	var updateStatus *walk.Label
	var availableUpdate *updateRelease
	var dismissed string
	var checking bool

	exe, _ := os.Executable()
	installed := wininstall.IsInstalledExe(exe)
	autoStart := branding.Toggle{Checked: installed && wininstall.AutoStartEnabled()}
	icon := branding.Icon()
	if icon != nil {
		defer icon.Dispose()
	}
	remove := branding.Button{Text: "Uninstall", Width: 108, Icon: appButtonIcon("trash"), Hidden: !installed}
	appsTab := branding.Button{Text: "Apps", Width: 108, Icon: appButtonIcon("play"), Primary: true}
	musicTab := branding.Button{Text: "Music", Width: 100, Icon: appButtonIcon("music")}
	settingsTab := branding.Button{Text: "Settings", Width: 108, Icon: appButtonIcon("settings")}
	retry := func(site string) {
		r := sites[site]
		r.mu.Lock()
		r.attempt++
		r.closeBrowser()
		r.mu.Unlock()
		r.start(ctx)
	}
	youtubeRetry := branding.Button{Text: "Retry", Width: 74, Click: func() { retry("youtube") }}
	biliRetry := branding.Button{Text: "Retry", Width: 74, Click: func() { retry("bilibili") }}
	browserRetry := branding.Button{Text: "Retry", Width: 74, Click: func() { retry("browser") }}
	show := func(page *walk.Composite) {
		appsPage.SetVisible(page == appsPage)
		if libraryPage != nil {
			libraryPage.SetVisible(page == libraryPage)
		}
		settingsPage.SetVisible(page == settingsPage)
		appsTab.SetSelected(page == appsPage)
		musicTab.SetSelected(page == libraryPage)
		settingsTab.SetSelected(page == settingsPage)
	}
	appsTab.Click = func() { show(appsPage) }
	settingsTab.Click = func() { show(settingsPage) }

	panel := SolidColorBrush{Color: branding.Panel}
	primary := Font{Family: "Segoe UI", PointSize: 11}
	title := Font{Family: "Segoe UI", PointSize: 20, Bold: true}
	section := Font{Family: "Segoe UI", PointSize: 13, Bold: true}
	done := make(chan struct{})
	defer close(done)
	fail := func(err error) {
		if err != nil {
			walk.MsgBox(window, "Audi Display Manager", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
		}
	}
	installUpdate := branding.Button{Text: "Download and install", Width: 172, Primary: true}
	later := branding.Button{Text: "Later", Width: 78}
	checkButton := branding.Button{Text: "Check for updates", Width: 150, Hidden: !installed}
	check := func(manual bool) {
		if !installed || checking {
			return
		}
		checking = true
		if manual {
			_ = feedback.SetText("Checking GitHub for updates…")
		}
		go func() {
			candidate, err := checkUpdate(ctx)
			window.Synchronize(func() {
				checking = false
				if err != nil {
					if manual {
						_ = feedback.SetText("Could not check for updates. Try again later.")
					}
					return
				}
				if candidate == nil {
					if manual {
						_ = feedback.SetText("You’re on the latest version.")
					}
					return
				}
				if manual {
					_ = feedback.SetText("")
				}
				if candidate.Tag == dismissed && !manual {
					return
				}
				availableUpdate = candidate
				_ = updateStatus.SetText("Version " + candidate.Tag + " is available")
				updatePanel.SetVisible(true)
			})
		}()
	}
	checkButton.Click = func() { check(true) }
	later.Click = func() {
		if checking {
			return
		}
		if availableUpdate != nil {
			dismissed = availableUpdate.Tag
		}
		updatePanel.SetVisible(false)
	}
	installUpdate.Click = func() {
		if checking || availableUpdate == nil {
			return
		}
		checking = true
		release := *availableUpdate
		installUpdate.SetEnabled(false)
		later.SetEnabled(false)
		_ = updateStatus.SetText("Downloading " + release.Tag + "…")
		go func() {
			path, err := downloadUpdate(ctx, release)
			window.Synchronize(func() {
				if err == nil {
					command := exec.Command(path, "--apply-update")
					err = command.Start()
					if err == nil {
						_ = command.Process.Release()
						_ = window.Close()
						return
					}
					_ = os.Remove(path)
				}
				checking = false
				installUpdate.SetEnabled(true)
				later.SetEnabled(true)
				_ = updateStatus.SetText("The update couldn’t start. Try again.")
				fail(err)
			})
		}()
	}
	library := newLibraryPanel(manager.library, &window, done, fail)
	musicTab.Click = func() { library.music.scanMod(); library.reload(); show(library.page) }
	remove.Click = func() {
		if !confirmRemoval(window) {
			return
		}
		if err := wininstall.Uninstall(exe); err != nil {
			fail(err)
			return
		}
		_ = window.Close()
	}
	autoStart.Changed = func(enabled bool) {
		if err := wininstall.SetAutoStart(enabled); err != nil {
			autoStart.Update(wininstall.AutoStartEnabled())
			fail(err)
		}
	}
	if err := (MainWindow{
		AssignTo: &window, Title: "Audi Display Manager", Icon: icon,
		Background: SolidColorBrush{Color: branding.Background},
		Font:       primary, MinSize: Size{Width: 608, Height: 500}, Size: Size{Width: 670, Height: 560},
		Layout: VBox{Margins: Margins{Left: 22, Top: 20, Right: 22, Bottom: 18}, Spacing: 10},
		Children: []Widget{
			Label{Text: "Audi Display Manager", Font: title, TextColor: branding.Text},
			Label{AssignTo: &status, Text: "Audi E5 disconnected", TextColor: branding.Muted, MinSize: Size{Height: 22}},
			Composite{AssignTo: &updatePanel, Visible: false, Background: panel, Layout: VBox{Margins: Margins{Left: 16, Top: 12, Right: 16, Bottom: 12}, Spacing: 8}, Children: []Widget{
				Label{AssignTo: &updateStatus, TextColor: branding.Text, Font: section},
				Label{Text: "Save your work. Display Manager will restart after the update.", TextColor: branding.Muted},
				Composite{Background: panel, Layout: HBox{MarginsZero: true, Spacing: 8}, Children: []Widget{installUpdate.Widget(), later.Widget(), HSpacer{}}},
			}},
			Composite{MaxSize: Size{Height: 36}, Layout: HBox{MarginsZero: true, Spacing: 8}, Children: []Widget{appsTab.Widget(), musicTab.Widget(), settingsTab.Widget(), HSpacer{}}},
			Composite{AssignTo: &appsPage, Background: panel, MaxSize: Size{Height: 182}, Layout: VBox{Margins: Margins{Left: 16, Top: 13, Right: 16, Bottom: 13}, Spacing: 10}, Children: []Widget{
				Composite{Background: panel, MaxSize: Size{Height: 40}, Layout: HBox{MarginsZero: true, Spacing: 12}, Children: []Widget{
					Label{Text: "Browser", Font: section, TextColor: branding.Text, MinSize: Size{Width: 92}},
					Label{AssignTo: &browserStatus, Text: "Idle", TextColor: branding.Muted, EllipsisMode: EllipsisEnd, StretchFactor: 1},
					browserRetry.Widget(),
				}},
				Composite{Background: panel, MaxSize: Size{Height: 40}, Layout: HBox{MarginsZero: true, Spacing: 12}, Children: []Widget{
					Label{Text: "YouTube", Font: section, TextColor: branding.Text, MinSize: Size{Width: 92}},
					Label{AssignTo: &youtubeStatus, Text: "Idle", TextColor: branding.Muted, EllipsisMode: EllipsisEnd, StretchFactor: 1},
					youtubeRetry.Widget(),
				}},
				Composite{Background: panel, MaxSize: Size{Height: 40}, Layout: HBox{MarginsZero: true, Spacing: 12}, Children: []Widget{
					Label{Text: "Bilibili", Font: section, TextColor: branding.Text, MinSize: Size{Width: 92}},
					Label{AssignTo: &biliStatus, Text: "Idle", TextColor: branding.Muted, EllipsisMode: EllipsisEnd, StretchFactor: 1},
					biliRetry.Widget(),
				}},
			}},
			library.widget(),
			Composite{AssignTo: &settingsPage, Visible: false, Background: panel, MaxSize: Size{Height: 85}, Layout: HBox{Margins: Margins{Left: 16, Top: 13, Right: 16, Bottom: 13}, Spacing: 10}, Children: []Widget{
				Composite{Visible: installed, Background: panel, Layout: HBox{MarginsZero: true, Spacing: 8}, Children: []Widget{
					autoStart.Widget("Start with BeamNG"),
					Label{Text: "Start with BeamNG", TextColor: branding.Text},
				}},
				HSpacer{},
				checkButton.Widget(),
				remove.Widget(),
			}},
			VSpacer{},
			Label{AssignTo: &feedback, Text: "", TextColor: branding.Muted, MinSize: Size{Height: 20}},
		},
	}).Create(); err != nil {
		return err
	}
	branding.DarkTitle(window.Handle())

	libraryPage = library.page
	library.init()
	autoStart.Init()
	for _, button := range []*branding.Button{&remove, &appsTab, &musicTab, &settingsTab, &browserRetry, &youtubeRetry, &biliRetry, &installUpdate, &later, &checkButton} {
		button.Init()
	}

	refresh := func() {
		statusText := "Audi E5 disconnected"
		for _, row := range []struct {
			id     string
			status *walk.Label
			retry  *branding.Button
		}{
			{"browser", browserStatus, &browserRetry}, {"youtube", youtubeStatus, &youtubeRetry}, {"bilibili", biliStatus, &biliRetry},
		} {
			site := sites[row.id]
			site.mu.Lock()
			state := "Idle"
			failed := site.problem != ""
			switch {
			case failed:
				state = site.problem
			case len(site.frame) > 0:
				state = "Streaming"
			case site.session != nil:
				state = "Connecting…"
			}
			site.mu.Unlock()
			_ = row.status.SetText(state)
			row.retry.SetEnabled(true)
		}
		for _, id := range []string{"browser", "youtube", "bilibili", "music"} {
			site := sites[id]
			site.mu.Lock()
			active := !site.lastSeen.IsZero() && time.Since(site.lastSeen) < 4*time.Second
			site.mu.Unlock()
			if active {
				label := map[string]string{"browser": "Browser", "youtube": "YouTube", "bilibili": "Bilibili", "music": "Music"}[id]
				statusText = "Audi E5 connected   ·   " + label
				break
			}
		}
		_ = status.SetText(statusText)

	}
	refresh()
	go func() {
		pulse := time.NewTicker(800 * time.Millisecond)
		defer pulse.Stop()
		for {
			select {
			case <-ctx.Done():
				window.Synchronize(func() { _ = window.Close() })
				return
			case <-done:
				return
			case <-pulse.C:
				window.Synchronize(refresh)
			}
		}
	}()
	window.Synchronize(func() { check(false) })
	window.Run()
	return nil
}

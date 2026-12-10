//go:build windows

package main

import (
	"context"
	"image"
	"image/png"
	"os"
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
	var status, track, feedback, browserStatus, youtubeStatus, biliStatus *walk.Label
	var appsPage, musicPage, settingsPage *walk.Composite

	exe, _ := os.Executable()
	installed := wininstall.IsInstalledExe(exe)
	autoStart := branding.Toggle{Checked: installed && wininstall.AutoStartEnabled()}
	icon := branding.Icon()
	if icon != nil {
		defer icon.Dispose()
	}
	add := branding.Button{Text: "Add music", Width: 124, Icon: appButtonIcon("add"), Primary: true}
	clear := branding.Button{Text: "Clear", Width: 84, Icon: appButtonIcon("trash"), Click: func() { manager.clearTrack() }}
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
		musicPage.SetVisible(page == musicPage)
		settingsPage.SetVisible(page == settingsPage)
		appsTab.SetSelected(page == appsPage)
		musicTab.SetSelected(page == musicPage)
		settingsTab.SetSelected(page == settingsPage)
	}
	appsTab.Click = func() { show(appsPage) }
	musicTab.Click = func() { show(musicPage) }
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
	add.Click = func() {
		dialog := walk.FileDialog{Title: "Add music", Filter: "Audio files (*.mp3;*.wav;*.flac;*.m4a;*.ogg;*.opus)|*.mp3;*.wav;*.flac;*.m4a;*.ogg;*.opus"}
		selected, err := dialog.ShowOpen(window)
		if err != nil {
			fail(err)
			return
		}
		if !selected {
			return
		}
		add.SetEnabled(false)
		_ = feedback.SetText("Preparing audio…")
		go func() {
			input, err := os.Open(dialog.FilePath)
			if err == nil {
				err = manager.saveTrack(dialog.FilePath, input)
				_ = input.Close()
			}
			select {
			case <-done:
				return
			default:
				window.Synchronize(func() {
					add.SetEnabled(true)
					_ = feedback.SetText("")
					fail(err)
				})
			}
		}()
	}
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
		Font:       primary, MinSize: Size{Width: 608, Height: 350}, Size: Size{Width: 654, Height: 375},
		Layout: VBox{Margins: Margins{Left: 22, Top: 20, Right: 22, Bottom: 18}, Spacing: 10},
		Children: []Widget{
			Label{Text: "Audi Display Manager", Font: title, TextColor: branding.Text},
			Label{AssignTo: &status, Text: "Audi E5 disconnected", TextColor: branding.Muted, MinSize: Size{Height: 22}},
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
			Composite{AssignTo: &musicPage, Visible: false, Background: panel, MaxSize: Size{Height: 160}, Layout: VBox{Margins: Margins{Left: 16, Top: 13, Right: 16, Bottom: 15}, Spacing: 8}, Children: []Widget{
				Label{Text: "Music", Font: section, TextColor: branding.Text},
				Composite{Background: panel, MaxSize: Size{Height: 36}, Layout: HBox{MarginsZero: true, Spacing: 9}, Children: []Widget{
					Label{AssignTo: &track, Text: "No music selected", EllipsisMode: EllipsisEnd, NoPrefix: true, TextColor: branding.Muted, StretchFactor: 1, MinSize: Size{Width: 140}},
					Composite{Background: panel, MinSize: Size{Width: 216}, MaxSize: Size{Width: 216}, Layout: HBox{MarginsZero: true, Spacing: 8}, Children: []Widget{
						clear.Widget(),
						add.Widget(),
					}},
				}},
			}},
			Composite{AssignTo: &settingsPage, Visible: false, Background: panel, MaxSize: Size{Height: 85}, Layout: HBox{Margins: Margins{Left: 16, Top: 13, Right: 16, Bottom: 13}, Spacing: 10}, Children: []Widget{
				Composite{Visible: installed, Background: panel, Layout: HBox{MarginsZero: true, Spacing: 8}, Children: []Widget{
					autoStart.Widget("Start with BeamNG"),
					Label{Text: "Start with BeamNG", TextColor: branding.Text},
				}},
				HSpacer{},
				remove.Widget(),
			}},
			VSpacer{},
			Label{AssignTo: &feedback, Text: "", TextColor: branding.Muted, MinSize: Size{Height: 20}},
		},
	}).Create(); err != nil {
		return err
	}
	branding.DarkTitle(window.Handle())

	autoStart.Init()
	for _, button := range []*branding.Button{&add, &clear, &remove, &appsTab, &musicTab, &settingsTab, &browserRetry, &youtubeRetry, &biliRetry} {
		button.Init()
	}

	refresh := func() {
		manager.mu.RLock()
		title := manager.title
		manager.mu.RUnlock()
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
		shown := title
		if shown == "" {
			shown = "No music selected"
		}
		_ = status.SetText(statusText)
		_ = track.SetText(shown)
		clear.SetEnabled(title != "")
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
	window.Run()
	return nil
}

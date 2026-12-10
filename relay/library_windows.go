//go:build windows

package main

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"

	"audi-display-manager/internal/branding"
	"github.com/lxn/walk"
	. "github.com/lxn/walk/declarative"
	"github.com/lxn/win"
)

const audioFilter = "Audio files|*.mp3;*.wav;*.flac;*.m4a;*.ogg;*.opus;*.aac"

type libraryPanel struct {
	music                                      *musicLibrary
	window                                     **walk.MainWindow
	page                                       *walk.Composite
	list                                       *walk.ListBox
	edit                                       *walk.LineEdit
	summary                                    *walk.Label
	progress                                   *walk.ProgressBar
	view                                       libraryView
	add, folder, title, cover, remove, refresh branding.Button
	busy                                       bool
	reloading                                  bool
	loaded                                     bool
	done                                       <-chan struct{}
	report                                     func(error)
}

func newLibraryPanel(library *musicLibrary, window **walk.MainWindow, done <-chan struct{}, report func(error)) *libraryPanel {
	p := &libraryPanel{music: library, window: window, done: done, report: report}
	p.add = branding.Button{Text: "Add files", Width: 112, Primary: true, Icon: appButtonIcon("add"), Click: p.addFiles}
	p.folder = branding.Button{Text: "Add folder", Width: 120, Icon: appButtonIcon("add"), Click: p.addFolder}
	p.title = branding.Button{Text: "Save title", Width: 105, Click: p.saveTitle}
	p.cover = branding.Button{Text: "Set cover", Width: 102, Click: p.setCover}
	p.remove = branding.Button{Text: "Remove", Width: 98, Icon: appButtonIcon("trash"), Click: p.removeTrack}
	p.refresh = branding.Button{Text: "Find Audi ZIP", Width: 124, Click: func() {
		p.music.scanMod()
		p.reload()
	}}
	return p
}

func (p *libraryPanel) widget() Composite {
	panel := SolidColorBrush{Color: branding.Panel}
	row := HBox{MarginsZero: true, Spacing: 8}
	return Composite{AssignTo: &p.page, Visible: false, Background: panel, MaxSize: Size{Height: 355},
		Layout: VBox{Margins: Margins{Left: 16, Top: 12, Right: 16, Bottom: 14}, Spacing: 7},
		Children: []Widget{
			Composite{Background: panel, MaxSize: Size{Height: 36}, Layout: row, Children: []Widget{
				Label{AssignTo: &p.summary, Text: "Library", TextColor: branding.Text, EllipsisMode: EllipsisEnd, NoPrefix: true, StretchFactor: 1},
				p.refresh.Widget(), p.folder.Widget(), p.add.Widget(),
			}},
			ListBox{AssignTo: &p.list, Model: []string{}, Background: SolidColorBrush{Color: branding.Background},
				MinSize: Size{Height: 115}, MaxSize: Size{Height: 208}, ItemStyler: musicRowStyler{p},
				OnCurrentIndexChanged: p.selectRow,
			},
			Composite{Background: panel, MaxSize: Size{Height: 36}, Layout: row, Children: []Widget{
				LineEdit{AssignTo: &p.edit, CueBanner: "Track title", Background: SolidColorBrush{Color: branding.Background}, MinSize: Size{Width: 105}, StretchFactor: 1},
				p.title.Widget(), p.cover.Widget(), p.remove.Widget(),
			}},
			ProgressBar{AssignTo: &p.progress, Visible: false, MaxSize: Size{Height: 8}, MarqueeMode: true},
		}}
}

func (p *libraryPanel) init() {
	for _, button := range []*branding.Button{&p.add, &p.folder, &p.title, &p.cover, &p.remove, &p.refresh} {
		button.Init()
	}
	p.edit.SetTextColor(branding.Text)
	p.reload()
}

func (p *libraryPanel) reload() {
	next := p.music.view()
	if p.loaded && reflect.DeepEqual(next, p.view) {
		return
	}
	p.loaded = true
	p.view = next
	labels := make([]string, 0, len(next.Tracks))
	index := -1
	for i, entry := range next.Tracks {
		label := entry.Title
		if entry.Stock {
			label += "    ·    Audi E5"
		}
		if entry.Cover != "" {
			label += "    ·    Cover"
		}
		labels = append(labels, label)
		if entry.ID == next.Selected {
			index = i
		}
	}
	p.reloading = true
	_ = p.list.SetModel(labels)
	_ = p.list.SetCurrentIndex(index)
	p.reloading = false
	caption := fmt.Sprintf("%d tracks", len(labels))
	if next.Mod != "" {
		caption += "  ·  " + next.Mod
	}
	_ = p.summary.SetText(caption)
	p.updateSelection()
}

func (p *libraryPanel) selected() (trackEntry, bool) {
	index := p.list.CurrentIndex()
	if index < 0 || index >= len(p.view.Tracks) {
		return trackEntry{}, false
	}
	return p.view.Tracks[index], true
}

func (p *libraryPanel) selectRow() {
	if p.reloading || p.edit == nil {
		return
	}
	if entry, ok := p.selected(); ok {
		p.report(p.music.selectTrack(entry.ID))
	}
	p.updateSelection()
}

func (p *libraryPanel) updateSelection() {
	entry, ok := p.selected()
	_ = p.edit.SetText(entry.Title)
	p.edit.SetEnabled(ok)
	for _, button := range []*branding.Button{&p.title, &p.cover, &p.remove} {
		button.SetEnabled(ok)
	}
}

func (p *libraryPanel) addFiles() {
	dialog := walk.FileDialog{Title: "Add music", Filter: audioFilter}
	selected, err := dialog.ShowOpenMultiple(*p.window)
	if err != nil {
		p.report(err)
		return
	}
	if selected {
		p.importPaths(func() ([]string, error) { return dialog.FilePaths, nil })
	}
}

func (p *libraryPanel) addFolder() {
	dialog := walk.FileDialog{Title: "Add a music folder"}
	selected, err := dialog.ShowBrowseFolder(*p.window)
	if err != nil {
		p.report(err)
		return
	}
	if !selected {
		return
	}
	p.importPaths(func() ([]string, error) {
		var paths []string
		err := filepath.WalkDir(dialog.FilePath, func(path string, item fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if item.Type().IsRegular() && audioName(path) {
				paths = append(paths, path)
			}
			return nil
		})
		return paths, err
	})
}

func (p *libraryPanel) importPaths(collect func() ([]string, error)) {
	if p.busy {
		return
	}
	p.busy = true
	p.add.SetEnabled(false)
	p.folder.SetEnabled(false)
	p.progress.SetVisible(true)
	_ = p.summary.SetText("Importing music…")
	go func() {
		paths, scanErr := collect()
		count, failed := 0, 0
		for _, path := range paths {
			select {
			case <-p.done:
				return
			default:
			}
			file, err := os.Open(path)
			if err == nil {
				_, err = p.music.importTrack(path, file)
				_ = file.Close()
			}
			if err != nil {
				failed++
			} else {
				count++
			}
		}
		select {
		case <-p.done:
			return
		default:
		}
		(*p.window).Synchronize(func() {
			p.busy = false
			p.add.SetEnabled(true)
			p.folder.SetEnabled(true)
			p.progress.SetVisible(false)
			p.reload()
			_ = p.summary.SetText(fmt.Sprintf("Added %d tracks  ·  %d skipped", count, failed))
			p.report(scanErr)
		})
	}()
}

func (p *libraryPanel) saveTitle() {
	entry, ok := p.selected()
	if !ok {
		return
	}
	p.report(p.music.renameTrack(entry.ID, p.edit.Text()))
	p.reload()
}

func (p *libraryPanel) setCover() {
	entry, ok := p.selected()
	if !ok {
		return
	}
	dialog := walk.FileDialog{Title: "Set track cover", Filter: "Cover images|*.png;*.jpg;*.jpeg"}
	selected, err := dialog.ShowOpen(*p.window)
	if err != nil {
		p.report(err)
		return
	}
	if !selected {
		return
	}
	file, err := os.Open(dialog.FilePath)
	if err == nil {
		err = p.music.setCover(entry.ID, file)
		_ = file.Close()
	}
	p.report(err)
	p.reload()
}

func (p *libraryPanel) removeTrack() {
	entry, ok := p.selected()
	if !ok {
		return
	}
	message := "Remove " + entry.Title + " from the display library?"
	if walk.MsgBox(*p.window, "Remove track", message, walk.MsgBoxYesNo|walk.MsgBoxDefButton2|walk.MsgBoxIconQuestion) != win.IDYES {
		return
	}
	p.report(p.music.removeTrack(entry.ID))
	p.reload()
}

type musicRowStyler struct{ panel *libraryPanel }

func (s musicRowStyler) ItemHeightDependsOnWidth() bool { return false }
func (s musicRowStyler) DefaultItemHeight() int         { return 34 }
func (s musicRowStyler) ItemHeight(_, _ int) int        { return 34 }
func (s musicRowStyler) StyleItem(style *walk.ListItemStyle) {
	current := style.Index()
	if current < 0 || current >= len(s.panel.view.Tracks) {
		return
	}
	entry := s.panel.view.Tracks[current]
	bounds := style.BoundsPixels()
	background := branding.Background
	if current == s.panel.list.CurrentIndex() {
		background = walk.RGB(44, 59, 80)
	}
	canvas := style.Canvas()
	if canvas == nil {
		return
	}
	brush, err := walk.NewSolidColorBrush(background)
	if err != nil {
		return
	}
	defer brush.Dispose()
	_ = canvas.FillRectanglePixels(brush, bounds)
	bounds.X += 9
	bounds.Width -= 18
	title := entry.Title
	if entry.Stock {
		title += "   ·   Audi E5"
	}
	if entry.Cover != "" {
		title += "   ·   Cover"
	}
	_ = canvas.DrawTextPixels(strings.TrimSpace(title), s.panel.list.Font(), branding.Text, bounds,
		walk.TextSingleLine|walk.TextVCenter|walk.TextEndEllipsis|walk.TextNoPrefix)
}

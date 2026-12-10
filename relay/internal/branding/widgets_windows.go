//go:build windows

package branding

import (
	"image"
	"unsafe"

	"github.com/lxn/walk"
	"github.com/lxn/walk/declarative"
	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

var (
	Background = walk.RGB(17, 19, 23)
	Panel      = walk.RGB(27, 30, 36)
	Text       = walk.RGB(237, 240, 246)
	Muted      = walk.RGB(164, 172, 184)
	Accent     = walk.RGB(151, 192, 246)
)

func DarkTitle(hwnd win.HWND) {
	proc := windows.NewLazySystemDLL("dwmapi.dll").NewProc("DwmSetWindowAttribute")
	if proc.Find() != nil {
		return
	}
	on := uint32(1)
	_, _, _ = proc.Call(uintptr(hwnd), 20, uintptr(unsafe.Pointer(&on)), 4)
}

type Toggle struct {
	window  *walk.CustomWidget
	Checked bool
	Changed func(bool)
}

func (toggle *Toggle) Widget(label string) declarative.CustomWidget {
	size := declarative.Size{Width: 46, Height: 26}
	return declarative.CustomWidget{
		AssignTo: &toggle.window,
		MinSize:  size, MaxSize: size, Alignment: declarative.AlignHNearVCenter, Style: win.WS_TABSTOP,
		Accessibility:       declarative.Accessibility{Name: label, Role: declarative.AccRoleCheckbutton, DefaultAction: "Toggle"},
		PaintMode:           declarative.PaintBuffered,
		PaintPixels:         toggle.paint,
		InvalidatesOnResize: true,
		OnMouseDown: func(_, _ int, button walk.MouseButton) {
			if button == walk.LeftButton {
				_ = toggle.window.SetFocus()
				toggle.flip()
			}
		},
		OnKeyUp: func(key walk.Key) {
			if key == walk.KeySpace || key == walk.KeyReturn {
				toggle.flip()
			}
		},
	}
}

func (toggle *Toggle) Update(value bool) {
	toggle.Checked = value
	if toggle.window == nil {
		return
	}
	state := walk.AccStateFocusable
	if value {
		state |= walk.AccStateChecked
	}
	_ = toggle.window.Accessibility().SetState(state)
	_ = toggle.window.Invalidate()
}

func (toggle *Toggle) Init() {
	toggle.Update(toggle.Checked)
	toggle.window.FocusedChanged().Attach(func() { _ = toggle.window.Invalidate() })
}

func (toggle *Toggle) flip() {
	toggle.Update(!toggle.Checked)
	if toggle.Changed != nil {
		toggle.Changed(toggle.Checked)
	}
}

func (toggle *Toggle) paint(canvas *walk.Canvas, _ walk.Rectangle) error {
	if toggle.window == nil {
		return nil
	}
	bounds := toggle.window.ClientBoundsPixels()
	dpi := canvas.DPI()
	px := func(value int) int { return max(1, (value*dpi+48)/96) }
	frame := newControlImage(bounds, Panel)
	width, height := px(38), px(20)
	x, y := (bounds.Width-width)/2, (bounds.Height-height)/2
	area := image.Rect(x, y, x+width, y+height)
	if toggle.window.Focused() {
		fillRounded(frame, area.Inset(-px(2)), float64(height), Accent)
		edge := area.Inset(-px(1))
		fillRounded(frame, edge, float64(height), Panel)
	}
	rail := walk.RGB(72, 81, 96)
	knob := Text
	inset := px(3)
	diameter := height - 2*inset
	left := x + inset
	if toggle.Checked {
		rail = Accent
		left = x + width - inset - diameter
		knob = walk.RGB(27, 41, 60)
	}
	fillRounded(frame, area, float64(height), rail)
	fillRounded(frame, image.Rect(left, y+inset, left+diameter, y+inset+diameter), float64(diameter), knob)
	return paintControlImage(canvas, frame, dpi)
}

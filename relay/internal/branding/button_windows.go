//go:build windows

package branding

import (
	"image"
	"image/color"
	"image/draw"
	"math"

	"github.com/lxn/walk"
	"github.com/lxn/walk/declarative"
	"github.com/lxn/win"
)

type Button struct {
	window  *walk.CustomWidget
	Text    string
	Width   int
	Icon    image.Image
	Primary bool
	Click   func()
	Hidden  bool
}

func (button *Button) Widget() declarative.CustomWidget {
	size := declarative.Size{Width: button.Width, Height: 36}
	activate := func() {
		if button.window.Enabled() && button.Click != nil {
			button.Click()
		}
	}
	return declarative.CustomWidget{
		AssignTo: &button.window, Visible: !button.Hidden,
		MinSize: size, MaxSize: size, Alignment: declarative.AlignHNearVCenter, Style: win.WS_TABSTOP,
		Accessibility: declarative.Accessibility{Name: button.Text, Role: declarative.AccRolePushbutton, DefaultAction: "Press"},
		PaintMode:     declarative.PaintBuffered, InvalidatesOnResize: true, PaintPixels: button.paint,
		OnMouseDown: func(_, _ int, mouse walk.MouseButton) {
			if mouse == walk.LeftButton {
				_ = button.window.SetFocus()
			}
		},
		OnMouseUp: func(_, _ int, mouse walk.MouseButton) {
			if mouse == walk.LeftButton {
				activate()
			}
		},
		OnKeyUp: func(key walk.Key) {
			if key == walk.KeySpace || key == walk.KeyReturn {
				activate()
			}
		},
	}
}

func (button *Button) Init() {
	button.window.FocusedChanged().Attach(func() { _ = button.window.Invalidate() })
}

func (button *Button) SetEnabled(enabled bool) {
	if button.window.Enabled() == enabled {
		return
	}
	button.window.SetEnabled(enabled)
	_ = button.window.Invalidate()
}

func (button *Button) SetVisible(visible bool) { button.window.SetVisible(visible) }

func (button *Button) SetSelected(selected bool) {
	if button.Primary == selected {
		return
	}
	button.Primary = selected
	_ = button.window.Invalidate()
}

func (button *Button) SetText(text string) {
	button.Text = text
	_ = button.window.Accessibility().SetName(text)
	_ = button.window.Invalidate()
}

func (button *Button) paint(canvas *walk.Canvas, _ walk.Rectangle) error {
	if button.window == nil {
		return nil
	}
	bounds := button.window.ClientBoundsPixels()
	dpi := canvas.DPI()
	px := func(value int) int { return max(1, int(math.Round(float64(value*dpi)/96))) }
	backdrop := button.window.Parent().Background()
	background := Panel
	if solid, ok := backdrop.(*walk.SolidColorBrush); ok {
		background = solid.Color()
	}
	frame := newControlImage(bounds, background)
	face, ink := walk.RGB(44, 51, 62), Text
	if button.Primary {
		face, ink = Accent, walk.RGB(19, 31, 49)
	}
	if !button.window.Enabled() {
		face, ink = walk.RGB(34, 39, 47), walk.RGB(122, 130, 143)
	}
	controlHeight := min(bounds.Height, px(36))
	top := (bounds.Height - controlHeight) / 2
	area := image.Rect(0, top, bounds.Width, top+controlHeight).Inset(px(1))
	if button.window.Focused() {
		fillRounded(frame, area, float64(px(9)), walk.RGB(202, 225, 255))
		area = area.Inset(px(2))
	}
	fillRounded(frame, area, float64(px(8)), face)

	textBounds, _, err := canvas.MeasureTextPixels(button.Text, button.window.Font(), bounds,
		walk.TextSingleLine|walk.TextNoPrefix|walk.DrawTextFormat(win.DT_CALCRECT))
	if err != nil {
		return err
	}
	span := min(textBounds.Width, bounds.Width-px(16))
	iconSize, gap := 0, 0
	if button.Icon != nil {
		iconSize, gap = px(16), px(7)
		span = min(span, bounds.Width-iconSize-gap-px(12))
	}
	x := max(px(4), (bounds.Width-span-iconSize-gap)/2)
	if iconSize > 0 {
		iconY := (bounds.Height - iconSize) / 2
		tintIcon(frame, button.Icon, image.Rect(x, iconY, x+iconSize, iconY+iconSize), ink)
		x += iconSize + gap
	}
	if err = paintControlImage(canvas, frame, dpi); err != nil {
		return err
	}
	return canvas.DrawTextPixels(button.Text, button.window.Font(), ink,
		walk.Rectangle{X: x, Width: bounds.Width - x - px(4), Height: bounds.Height},
		walk.TextSingleLine|walk.TextVCenter|walk.TextNoPrefix|walk.TextEndEllipsis)
}

func newControlImage(bounds walk.Rectangle, background walk.Color) *image.RGBA {
	canvas := image.NewRGBA(image.Rect(0, 0, bounds.Width, bounds.Height))
	draw.Draw(canvas, canvas.Bounds(), image.NewUniform(nativeColor(background)), image.Point{}, draw.Src)
	return canvas
}

func nativeColor(value walk.Color) color.RGBA {
	v := uint32(value)
	return color.RGBA{R: uint8(v), G: uint8(v >> 8), B: uint8(v >> 16), A: 255}
}

func paintControlImage(canvas *walk.Canvas, source image.Image, dpi int) error {
	bitmap, err := walk.NewBitmapFromImageForDPI(source, dpi)
	if err != nil {
		return err
	}
	defer bitmap.Dispose()
	return canvas.DrawImagePixels(bitmap, walk.Point{})
}

func fillRounded(target *image.RGBA, area image.Rectangle, radius float64, fill walk.Color) {
	cx, cy := float64(area.Min.X+area.Max.X)/2, float64(area.Min.Y+area.Max.Y)/2
	hx, hy := float64(area.Dx())/2, float64(area.Dy())/2
	radius = min(radius, min(hx, hy))
	value := nativeColor(fill)
	for y := area.Min.Y; y < area.Max.Y; y++ {
		for x := area.Min.X; x < area.Max.X; x++ {
			u := math.Abs(float64(x)+.5-cx) - hx + radius
			v := math.Abs(float64(y)+.5-cy) - hy + radius
			distance := math.Hypot(max(u, 0), max(v, 0)) + min(max(u, v), 0) - radius
			opacity := max(0, min(1, .5-distance))
			blendPixel(target, x, y, value, opacity)
		}
	}
}

func blendPixel(target *image.RGBA, x, y int, value color.RGBA, opacity float64) {
	if opacity <= 0 {
		return
	}
	under := target.RGBAAt(x, y)
	blend := func(front, back uint8) uint8 {
		return uint8(math.Round(float64(front)*opacity + float64(back)*(1-opacity)))
	}
	target.SetRGBA(x, y, color.RGBA{R: blend(value.R, under.R), G: blend(value.G, under.G), B: blend(value.B, under.B), A: 255})
}

func tintIcon(target *image.RGBA, source image.Image, area image.Rectangle, tint walk.Color) {
	from := source.Bounds()
	value := nativeColor(tint)
	for y := range area.Dy() {
		for x := range area.Dx() {
			sum := uint32(0)
			for _, dy := range []float64{.125, .375, .625, .875} {
				for _, dx := range []float64{.125, .375, .625, .875} {
					sx := from.Min.X + int((float64(x)+dx)*float64(from.Dx())/float64(area.Dx()))
					sy := from.Min.Y + int((float64(y)+dy)*float64(from.Dy())/float64(area.Dy()))
					_, _, _, a := source.At(sx, sy).RGBA()
					sum += a
				}
			}
			blendPixel(target, area.Min.X+x, area.Min.Y+y, value, float64(sum)/(16*65535))
		}
	}
}

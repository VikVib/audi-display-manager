//go:build windows

package branding

import (
	"bytes"
	_ "embed"
	"image"
	"image/png"
	"unsafe"

	"github.com/lxn/walk"
	"golang.org/x/sys/windows"
)

//go:embed car.png
var car []byte

func Icon() *walk.Icon {
	decoded := CarImage()
	if decoded == nil {
		return nil
	}
	icon, _ := walk.NewIconFromImage(decoded)
	return icon
}

func CarImage() image.Image {
	decoded, _ := png.Decode(bytes.NewReader(car))
	return decoded
}

func SetAppID(id string) {
	value, err := windows.UTF16PtrFromString(id)
	if err != nil {
		return
	}
	proc := windows.NewLazySystemDLL("shell32.dll").NewProc("SetCurrentProcessExplicitAppUserModelID")
	if proc.Find() == nil {
		_, _, _ = proc.Call(uintptr(unsafe.Pointer(value)))
	}
}

//go:build windows

package main

import (
	"log"
	"syscall"
	"time"
	"unsafe"

	"github.com/wailsapp/wails/v3/pkg/w32"
)

// appUserModelID identifies the application to the Windows shell.
//
// Without it the shell cannot tell which program the window belongs to,
// and falls back to a generic placeholder in the title bar instead of the
// icon from the executable.
const appUserModelID = "com.qiuweirun.2fa-desktop"

// The icon group in the executable. The Wails build puts it at id 3, and
// the individual images of the group at the ids 1 and up.
const iconResourceID = 3

const (
	swpNoMove       = 0x0002
	swpNoSize       = 0x0001
	swpNoZOrder     = 0x0004
	swpNoActivate   = 0x0010
	swpFrameChanged = 0x0020

	redrawFrame      = 0x0400
	redrawInvalidate = 0x0001
	redrawErase      = 0x0004
)

var shell32 = syscall.NewLazyDLL("shell32.dll")

// setAppUserModelID tells Windows which application this is.
//
// It has to happen before any window exists, because the shell reads it
// when the window is created.
func setAppUserModelID(id string) {
	proc := shell32.NewProc("SetCurrentProcessExplicitAppUserModelID")
	ptr, err := syscall.UTF16PtrFromString(id)
	if err != nil {
		log.Printf("set the app user model id: %v", err)
		return
	}
	if ret, _, err := proc.Call(uintptr(unsafe.Pointer(ptr))); ret != 0 {
		log.Printf("set the app user model id: %v", err)
	}
}

// applyWindowIcon puts the application icon on the main window.
//
// Wails does not set the icon of the window on Windows, and the framework
// does not expose the window handle, so it is looked up by title and the
// lookup repeats until the window exists.
func applyWindowIcon(title string, png []byte) {
	go func() {
		deadline := time.Now().Add(10 * time.Second)
		for time.Now().Before(deadline) {
			hwnd := w32.FindWindowW(nil, w32.MustStringToUTF16Ptr(title))
			if hwnd != 0 {
				setWindowIcon(hwnd, png)
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
		log.Printf("the window icon was not applied")
	}()
}

// setWindowIcon puts the application icon on the window.
//
// The icon is loaded from the resources of the program, where the build
// puts it, because the group there holds every size the shell asks for.
// The framework can also build an icon from the image, but that one holds
// a single size, so the shell has to scale it wherever it is drawn.
//
// The image is only used when the program carries no icon resource, which
// is the case in the development build.
func setWindowIcon(hwnd w32.HWND, png []byte) {
	icon := iconFromResource()
	if icon == 0 {
		icon = iconFromImage(png)
		if icon == 0 {
			return
		}
	}

	// The title bar draws the small icon and the task bar the large one.
	// The framework only sends the small one, so the large one is sent
	// here as well: without it the task bar keeps a generic placeholder.
	w32.SendMessage(hwnd, w32.WM_SETICON, w32.ICON_BIG, uintptr(icon))
	w32.SendMessage(hwnd, w32.WM_SETICON, w32.ICON_SMALL, uintptr(icon))
	w32.SetWindowIcon(hwnd, icon)
	w32.SetApplicationIcon(hwnd, icon)

	// The frame is only drawn again when the window is told to do so, and
	// the title bar is part of it.
	w32.SetWindowPos(hwnd, 0, 0, 0, 0, 0,
		swpNoMove|swpNoSize|swpNoZOrder|swpNoActivate|swpFrameChanged)
	w32.RedrawWindow(hwnd, nil, 0, redrawFrame|redrawInvalidate|redrawErase)
	w32.InvalidateRect(hwnd, nil, true)
}

// iconFromResource loads the icon group from the resources of the program.
//
// It returns zero when the program carries no icon at all, which happens
// when it is built without the resource file.
func iconFromResource() w32.HICON {
	return w32.LoadIconWithResourceID(w32.GetModuleHandle(""), iconResourceID)
}

// iconFromImage makes an icon from the image of the application.
//
// The image holds a single size, so the shell scales it as it sees fit.
// It is the fallback for the builds that carry no icon resource.
func iconFromImage(png []byte) w32.HICON {
	if len(png) == 0 {
		return 0
	}
	icon, err := w32.CreateLargeHIconFromImage(png)
	if err != nil {
		log.Printf("the window icon was not built from the image: %v", err)
		return 0
	}
	return icon
}

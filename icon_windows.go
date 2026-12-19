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

const (
	// The icon group in the executable. The Wails build puts it at id 3.
	iconResourceID = 3
	// The resource type of an icon group.
	resourceGroupIcon = 14
	// The size of the icon in the title bar.
	iconSmallSize = 16
	// The size of the icon in the task bar.
	iconLargeSize = 32
)

const (
	swpNoMove       = 0x0002
	swpNoSize       = 0x0001
	swpNoZOrder     = 0x0004
	swpNoActivate   = 0x0010
	swpFrameChanged = 0x0020

	redrawFrame      = 0x0400
	redrawInvalidate = 0x0001
	redrawErase      = 0x0004

	// The message that arrives when a window is created.
	wmCreate = 0x0001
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
// Wails only assigns the large icon to the window, and the Windows title
// bar draws the small one, so without this the title bar keeps the
// generic placeholder. The framework does not expose the window handle,
// so it is looked up by title and the lookup repeats until the window
// exists.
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

// applyIconToWindow puts the icon from the executable on the window.
//
// The icon is loaded from the resources of the program, where the build
// puts it. The image helpers of the framework cannot be used for this:
// they build an incomplete icon file and end up with a blank one.
func applyIconToWindow(hwnd uintptr) {
	icon := w32.LoadIconWithResourceID(w32.GetModuleHandle(""), iconResourceID)
	if icon == 0 {
		return
	}

	// The same handle serves both sizes. The title bar draws the small
	// icon and the task bar the large one, and Windows scales the icon
	// down for the title bar on its own.
	w32.SetWindowIcon(w32.HWND(hwnd), icon)
	w32.SetApplicationIcon(hwnd, icon)
}

// setWindowIcon puts the icon from the executable on the window.
//
// The icon is loaded from the resources of the program, where the build
// puts it. The image helpers of the framework cannot be used for this:
// they build an incomplete icon file and end up with a blank one.
func setWindowIcon(hwnd w32.HWND, png []byte) {
	applyIconToWindow(uintptr(hwnd))

	// The frame is only drawn again when the window is told to do so, and
	// the title bar is part of it.
	w32.SetWindowPos(hwnd, 0, 0, 0, 0, 0,
		swpNoMove|swpNoSize|swpNoZOrder|swpNoActivate|swpFrameChanged)
	w32.RedrawWindow(hwnd, nil, 0, redrawFrame|redrawInvalidate|redrawErase)
	w32.InvalidateRect(hwnd, nil, true)
}

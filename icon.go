package main

import _ "embed"

// appIconPNG is the application icon. It is shown in the window title bar
// and on the task bar, and the Windows executable resource is generated
// from the same image, so the icon looks the same everywhere.
//
//go:embed build/appicon.png
var appIconPNG []byte

// trayIconPNG is the smaller icon for the notification area.
//
//go:embed trayicon.png
var trayIconPNG []byte

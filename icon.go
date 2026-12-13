package main

import _ "embed"

// trayIconPNG is the tray icon, embedded so the application needs no
// external asset files at runtime.
//
//go:embed trayicon.png
var trayIconPNG []byte

//go:build !windows

package main

// setAppUserModelID does nothing outside Windows.
func setAppUserModelID(id string) {}

// applyWindowIcon does nothing outside Windows, where the window manager
// picks up the icon on its own.
func applyWindowIcon(title string, png []byte) {}

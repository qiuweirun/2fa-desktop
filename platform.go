package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"log"
	"os"
	"path/filepath"

	"github.com/qiuweirun/2fa-desktop/internal/core"
	"github.com/zalando/go-keyring"
)

// systemKeyring returns the operating system credential store.
//
// It never fails: when the keyring is unavailable the vault simply asks
// for the master password on every start.
func systemKeyring() core.Keyring {
	return &osKeyring{}
}

// osKeyring wraps the go-keyring library.
type osKeyring struct{}

func (k *osKeyring) Get(service, user string) (string, error) {
	return keyring.Get(service, user)
}

func (k *osKeyring) Set(service, user, secret string) error {
	return keyring.Set(service, user, secret)
}

func (k *osKeyring) Delete(service, user string) error {
	return keyring.Delete(service, user)
}

// vaultPath returns the path of the encrypted database.
func vaultPath() string {
	dir, err := core.DefaultDataDir()
	if err != nil {
		log.Printf("locate the data directory: %v", err)
		return "2fa-desktop.db"
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		log.Printf("create the data directory: %v", err)
	}
	return filepath.Join(dir, "vault.db")
}

// openStore opens the encrypted vault.
func openStore() (*core.Store, error) {
	return core.Open(vaultPath())
}

// trayIcon returns the tray icon.
//
// The icon is embedded so the application needs no external asset files at
// runtime.
func trayIcon() []byte {
	return trayIconPNG
}

// trayDarkIcon returns the tray icon for the dark theme.
//
// The notification area is dark in that theme, so the icon of the light
// theme almost vanishes on it. The shape is kept and only the colour is
// turned light, so both icons read as the same one. It is drawn here
// instead of being kept as a second image file, because then the two can
// never drift apart.
func trayDarkIcon() []byte {
	img, err := png.Decode(bytes.NewReader(trayIconPNG))
	if err != nil {
		log.Printf("decode the tray icon: %v", err)
		return nil
	}

	bounds := img.Bounds()
	out := image.NewNRGBA(bounds)
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			// Only the transparency of the original is kept: the shape
			// is a silhouette, so a flat colour keeps its outline.
			_, _, _, alpha := img.At(x, y).RGBA()
			out.SetNRGBA(x, y, color.NRGBA{
				R: 0xf2, G: 0xf3, B: 0xf6, A: uint8(alpha >> 8),
			})
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, out); err != nil {
		log.Printf("encode the tray icon: %v", err)
		return nil
	}
	return buf.Bytes()
}

// appIcon returns the application icon, used for the window and the task
// bar.
func appIcon() []byte {
	return appIconPNG
}

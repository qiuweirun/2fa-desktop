package main

import (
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
// A tiny built-in icon is used so the application works without shipping
// binary assets; a proper icon file replaces it later.
func trayIcon() []byte {
	return trayIconPNG
}

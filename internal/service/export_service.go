package service

import (
	"archive/zip"
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/qiuweirun/2fa-desktop/internal/core"
	"github.com/skip2/go-qrcode"
)

// ExportService writes the accounts of the vault in the formats other
// programs understand.
//
// The encrypted backup of the BackupService is for this program alone.
// The formats written here are the ones every other authenticator reads,
// so the accounts can be moved to another program or read with a phone
// camera.
//
// They hold the secrets in clear text. The vault has to be unlocked, and
// that is the whole condition: the master password is not asked for
// again. The key of the vault is in the memory of the program anyway,
// so a password on top of it would not stop anyone who can look there.
type ExportService struct {
	vault *core.Vault
}

// NewExportService creates an ExportService.
func NewExportService(vault *core.Vault) *ExportService {
	return &ExportService{vault: vault}
}

// ExportURI writes the otpauth:// URI of every account, one per line.
//
// It is the format the batch import reads, so a round trip through a
// text file keeps every account.
func (s *ExportService) ExportURI(path string) error {
	accounts, err := s.accounts()
	if err != nil {
		return err
	}

	var out strings.Builder
	for _, a := range accounts {
		out.WriteString(a.ToOTPAuthURI())
		out.WriteString("\n")
	}
	return os.WriteFile(path, []byte(out.String()), 0o600)
}

// ExportQR writes a picture of the QR code of every account into a zip
// file.
//
// One file per account would ask the user for a place thirty times, so
// the pictures are gathered in a single archive.
func (s *ExportService) ExportQR(path string) error {
	accounts, err := s.accounts()
	if err != nil {
		return err
	}
	return writeQRAchive(path, accounts)
}

// writeQRAchive puts a picture of every account into a zip file.
func writeQRAchive(path string, accounts []core.Account) (err error) {
	file, err := os.Create(path)
	if err != nil {
		return fmt.Errorf("create the archive: %w", err)
	}
	defer func() {
		if cerr := file.Close(); err == nil && cerr != nil {
			err = fmt.Errorf("close the archive: %w", cerr)
		}
	}()

	archive := zip.NewWriter(file)
	for _, a := range accounts {
		picture, err := qrcode.Encode(a.ToOTPAuthURI(), qrcode.Medium, 512)
		if err != nil {
			archive.Close()
			return fmt.Errorf("draw the code of %s: %w", a.Name, err)
		}
		entry, err := archive.Create(qrFileName(a))
		if err != nil {
			archive.Close()
			return fmt.Errorf("add %s to the archive: %w", a.Name, err)
		}
		if _, err := entry.Write(picture); err != nil {
			archive.Close()
			return fmt.Errorf("write %s: %w", a.Name, err)
		}
	}

	// The archive has to be closed before the file, or the central
	// directory that makes it readable is missing.
	return archive.Close()
}

// accounts returns every account with its secret.
//
// The vault has to be unlocked. The secrets are not in the interface
// anywhere else, so this is the one place they leave the program.
func (s *ExportService) accounts() ([]core.Account, error) {
	if !s.vault.Unlocked() {
		return nil, errors.New("the vault is locked")
	}
	return s.vault.Store().Accounts()
}

// qrFileName builds the name of the picture of an account.
//
// The name of the account is free text, so the parts of it that a file
// system refuses are replaced.
func qrFileName(a core.Account) string {
	base := a.Name
	if base == "" {
		base = a.Issuer
	}
	if base == "" {
		base = a.Account
	}
	if base == "" {
		base = "account"
	}
	base = cleanFileName(base)
	if a.Account != "" {
		base += "-" + cleanFileName(a.Account)
	}
	return base + ".png"
}

// cleanFileName removes the characters a file system refuses.
func cleanFileName(name string) string {
	replaced := strings.Map(func(r rune) rune {
		switch r {
		case '/', '\\', ':', '*', '?', '"', '<', '>', '|':
			return '_'
		}
		if r < 32 {
			return '_'
		}
		return r
	}, name)
	return strings.TrimSpace(replaced)
}

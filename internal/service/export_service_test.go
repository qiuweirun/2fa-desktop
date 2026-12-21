package service

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/qiuweirun/2fa-desktop/internal/core"
)

const masterPassword = "a good password"

func newTestExportService(t *testing.T) (*ExportService, *core.Store) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "vault.db")
	store, err := core.Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	vault := core.NewVault(core.VaultOptions{Store: store})
	if err := store.Initialize(masterPassword); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if err := store.Unlock(masterPassword); err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	return NewExportService(vault), store
}

// TestExportURIWritesEveryAccount checks that the file holds the URI of
// every account, with its secret, because that is what the other
// authenticators read.
func TestExportURIWritesEveryAccount(t *testing.T) {
	svc, store := newTestExportService(t)
	if _, err := store.Add(core.Account{
		Name:    "Example",
		Account: "alice@example.com",
		Issuer:  "Example",
		Type:    core.TypeTOTP,
		Secret:  "JBSWY3DPEHPK3PXP",
		Period:  30,
	}); err != nil {
		t.Fatalf("Add: %v", err)
	}

	path := filepath.Join(t.TempDir(), "accounts.txt")
	if err := svc.ExportURI(path); err != nil {
		t.Fatalf("ExportURI: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	text := string(data)
	if !strings.Contains(text, "otpauth://totp/Example:alice@example.com") {
		t.Fatalf("the file does not hold the URI of the account: %q", text)
	}
	if !strings.Contains(text, "secret=JBSWY3DPEHPK3PXP") {
		t.Fatalf("the file does not hold the secret of the account: %q", text)
	}
}

// TestExportURIRoundTrip checks that the file can be read back by the
// import of the program, so an export is not a dead end.
func TestExportURIRoundTrip(t *testing.T) {
	svc, store := newTestExportService(t)
	if _, err := store.Add(core.Account{
		Name:    "Example",
		Account: "alice@example.com",
		Issuer:  "Example",
		Type:    core.TypeTOTP,
		Secret:  "JBSWY3DPEHPK3PXP",
		Period:  30,
	}); err != nil {
		t.Fatalf("Add: %v", err)
	}

	path := filepath.Join(t.TempDir(), "accounts.txt")
	if err := svc.ExportURI(path); err != nil {
		t.Fatalf("ExportURI: %v", err)
	}

	parsed, _, err := core.ParseOTPAuthURIs(mustRead(t, path))
	if err != nil {
		t.Fatalf("ParseOTPAuthURIs: %v", err)
	}
	if len(parsed) != 1 {
		t.Fatalf("the file holds %d accounts, want 1", len(parsed))
	}
	if parsed[0].Secret != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("the secret came back as %q", parsed[0].Secret)
	}
}

// TestExportQRMakesAnArchive checks that the pictures of the accounts end
// up in a readable archive.
func TestExportQRMakesAnArchive(t *testing.T) {
	svc, store := newTestExportService(t)
	if _, err := store.Add(core.Account{
		Name:    "Example",
		Account: "alice@example.com",
		Issuer:  "Example",
		Type:    core.TypeTOTP,
		Secret:  "JBSWY3DPEHPK3PXP",
		Period:  30,
	}); err != nil {
		t.Fatalf("Add: %v", err)
	}

	path := filepath.Join(t.TempDir(), "qr.zip")
	if err := svc.ExportQR(path); err != nil {
		t.Fatalf("ExportQR: %v", err)
	}

	reader, err := zip.OpenReader(path)
	if err != nil {
		t.Fatalf("the archive is not readable: %v", err)
	}
	defer reader.Close()

	if len(reader.File) != 1 {
		t.Fatalf("the archive holds %d files, want 1", len(reader.File))
	}
	if !strings.HasSuffix(reader.File[0].Name, ".png") {
		t.Fatalf("the archive holds %q, want a picture", reader.File[0].Name)
	}
	if reader.File[0].UncompressedSize64 == 0 {
		t.Fatal("the picture in the archive is empty")
	}
}

// TestExportRefusesALockedVault makes sure nothing leaves the program
// while the vault is closed. That is the only condition of an export.
func TestExportRefusesALockedVault(t *testing.T) {
	svc, store := newTestExportService(t)
	store.Lock()

	path := filepath.Join(t.TempDir(), "accounts.txt")
	if err := svc.ExportURI(path); err == nil {
		t.Fatal("the export must refuse a locked vault")
	}
	if err := svc.ExportQR(filepath.Join(t.TempDir(), "qr.zip")); err == nil {
		t.Fatal("the export must refuse a locked vault")
	}
}

// TestQRFileNameIsSafe checks that the name of an account, which is free
// text, cannot break the archive.
func TestQRFileNameIsSafe(t *testing.T) {
	name := qrFileName(core.Account{
		Name:    `Git/Hub: "a<b>c|d?e*f`,
		Account: "alice@example.com",
	})
	if strings.ContainsAny(name, `/\:*?"<>|`) {
		t.Fatalf("the name %q still holds a character a file system refuses", name)
	}
	if !strings.HasSuffix(name, ".png") {
		t.Fatalf("the name %q is not a picture", name)
	}
}

func mustRead(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	return string(data)
}

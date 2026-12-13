package core

import (
	"errors"
	"path/filepath"
	"testing"
	"time"
)

// memKeyring is an in-memory Keyring for the tests.
type memKeyring struct {
	values map[string]string
}

func newMemKeyring() *memKeyring {
	return &memKeyring{values: map[string]string{}}
}

func (m *memKeyring) Get(service, user string) (string, error) {
	v, ok := m.values[service+"/"+user]
	if !ok {
		return "", errors.New("not found")
	}
	return v, nil
}

func (m *memKeyring) Set(service, user, secret string) error {
	m.values[service+"/"+user] = secret
	return nil
}

func (m *memKeyring) Delete(service, user string) error {
	delete(m.values, service+"/"+user)
	return nil
}

func newTestVault(t *testing.T) (*Vault, *memKeyring, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "vault.db")
	store, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := store.Initialize("a good password"); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	// Windows keeps the file locked while a handle is open, so the store
	// has to be closed before the temporary directory is removed.
	t.Cleanup(func() { store.Close() })

	keyring := newMemKeyring()
	vault := NewVault(VaultOptions{
		Store:      store,
		Keyring:    keyring,
		SessionTTL: time.Hour,
	})
	return vault, keyring, path
}

func TestVaultUnlockCreatesSession(t *testing.T) {
	vault, keyring, _ := newTestVault(t)

	if err := vault.Unlock("a good password"); err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	if !vault.Unlocked() {
		t.Fatal("the vault should be unlocked")
	}
	if vault.Session().Token == "" {
		t.Fatal("the session should carry a token")
	}
	if _, err := keyring.Get(keyringService, keyringUser); err != nil {
		t.Fatalf("the unlock token should be cached in the keyring: %v", err)
	}
}

func TestVaultUnlockWithToken(t *testing.T) {
	vault, keyring, _ := newTestVault(t)

	if err := vault.Unlock("a good password"); err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	vault.Lock()
	if vault.Unlocked() {
		t.Fatal("the vault should be locked")
	}

	// The same vault should unlock again with the cached token.
	if err := vault.UnlockWithToken(); err != nil {
		t.Fatalf("UnlockWithToken: %v", err)
	}
	if !vault.Unlocked() {
		t.Fatal("the vault should be unlocked")
	}
	if _, err := keyring.Get(keyringService, keyringUser); err != nil {
		t.Fatalf("the unlock token should still be cached: %v", err)
	}
}

func TestVaultUnlockWithTokenFailsWithoutKeyring(t *testing.T) {
	vault, _, _ := newTestVault(t)
	if err := vault.UnlockWithToken(); err == nil {
		t.Fatal("unlocking without a stored token must fail")
	}
}

func TestVaultLockClearsSession(t *testing.T) {
	vault, keyring, _ := newTestVault(t)

	if err := vault.Unlock("a good password"); err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	vault.Lock()

	if vault.Session().Token != "" {
		t.Fatal("locking should clear the in-memory session")
	}
	if vault.Unlocked() {
		t.Fatal("locking should wipe the key from memory")
	}
	// The cached unlock token stays, so the user does not have to type the
	// password again on the next start.
	if _, err := keyring.Get(keyringService, keyringUser); err != nil {
		t.Fatal("locking should keep the cached unlock token")
	}
}

func TestVaultForgetSessionRemovesToken(t *testing.T) {
	vault, keyring, _ := newTestVault(t)

	if err := vault.Unlock("a good password"); err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	vault.ForgetSession()

	if _, err := keyring.Get(keyringService, keyringUser); err == nil {
		t.Fatal("forgetting the session should remove the cached unlock token")
	}
}

func TestVaultIdleTimeout(t *testing.T) {
	vault, _, _ := newTestVault(t)
	vault.SetIdleTimeout(time.Millisecond * 50)

	if err := vault.Unlock("a good password"); err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	time.Sleep(time.Millisecond * 80)

	if !vault.Expired() {
		t.Fatal("the vault should expire after the idle timeout")
	}
}

func TestVaultTouchResetsIdleTimer(t *testing.T) {
	vault, _, _ := newTestVault(t)
	vault.SetIdleTimeout(time.Millisecond * 200)

	if err := vault.Unlock("a good password"); err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	time.Sleep(time.Millisecond * 100)
	vault.Touch()
	time.Sleep(time.Millisecond * 100)

	if vault.Expired() {
		t.Fatal("activity should reset the idle timer")
	}
}

func TestBackupRoundTrip(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "backup.2fabak")

	accounts := []Account{
		{
			Name: "GitHub", Account: "alice@example.com", Issuer: "GitHub",
			Type: TypeTOTP, Secret: "JBSWY3DPEHPK3PXP", Tags: []string{"work"},
		},
		{
			Name: "AWS", Account: "ops", Issuer: "AWS",
			Type: TypeTOTP, Secret: "KRSXG5CTMVRXEZLU",
		},
	}
	if err := ExportBackup(path, "backup passphrase", accounts); err != nil {
		t.Fatalf("ExportBackup: %v", err)
	}

	got, err := ImportBackup(path, "backup passphrase")
	if err != nil {
		t.Fatalf("ImportBackup: %v", err)
	}
	if len(got) != len(accounts) {
		t.Fatalf("expected %d accounts, got %d", len(accounts), len(got))
	}
	for i, a := range got {
		if a.Secret != accounts[i].Secret {
			t.Fatalf("secret mismatch at %d: %q vs %q", i, a.Secret, accounts[i].Secret)
		}
		if a.Name != accounts[i].Name {
			t.Fatalf("name mismatch at %d: %q vs %q", i, a.Name, accounts[i].Name)
		}
	}
}

func TestBackupRejectsWrongPassphrase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "backup.2fabak")
	if err := ExportBackup(path, "backup passphrase", []Account{{
		Name: "GitHub", Type: TypeTOTP, Secret: "JBSWY3DPEHPK3PXP",
	}}); err != nil {
		t.Fatalf("ExportBackup: %v", err)
	}

	if _, err := ImportBackup(path, "the wrong passphrase"); err == nil {
		t.Fatal("importing with a wrong passphrase must fail")
	}
}

func TestBackupRejectsShortPassphrase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "backup.2fabak")
	if err := ExportBackup(path, "short", nil); err == nil {
		t.Fatal("a short passphrase must be rejected")
	}
}

func TestBackupRejectsForeignFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "notabackup")
	if err := writeFile(path, "hello world"); err != nil {
		t.Fatalf("write: %v", err)
	}
	if _, err := ImportBackup(path, "a good passphrase"); err == nil {
		t.Fatal("a foreign file must be rejected")
	}
}

// TestBackupFileIsEncrypted makes sure the exported file does not leak the
// secrets in clear text.
func TestBackupFileIsEncrypted(t *testing.T) {
	path := filepath.Join(t.TempDir(), "backup.2fabak")
	const secret = "JBSWY3DPEHPK3PXP"
	if err := ExportBackup(path, "backup passphrase", []Account{{
		Name: "GitHub", Type: TypeTOTP, Secret: secret,
	}}); err != nil {
		t.Fatalf("ExportBackup: %v", err)
	}
	raw, err := readFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if contains(raw, secret) {
		t.Fatal("the backup file contains the secret in clear text")
	}
}

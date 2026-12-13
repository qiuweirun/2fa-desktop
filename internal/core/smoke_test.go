package core

import (
	"os"
	"path/filepath"
	"testing"
)

// TestSmokeVaultLifecycle walks through the flow a user performs: create
// the vault, add an account, read it back, copy the code and lock.
func TestSmokeVaultLifecycle(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "vault.db")

	store, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer store.Close()

	if store.Initialized() {
		t.Fatal("a fresh vault should not be initialized")
	}
	if err := store.Initialize("a good password"); err != nil {
		t.Fatalf("Initialize: %v", err)
	}

	vault := NewVault(VaultOptions{Store: store})
	if err := vault.Unlock("a good password"); err != nil {
		t.Fatalf("Unlock: %v", err)
	}

	id, err := store.Add(Account{
		Name:    "GitHub",
		Account: "alice@example.com",
		Issuer:  "GitHub",
		Type:    TypeTOTP,
		Secret:  "JBSWY3DPEHPK3PXP",
		Digit:   6,
		Period:  30,
	})
	if err != nil {
		t.Fatalf("Add: %v", err)
	}

	accounts, err := store.Accounts()
	if err != nil {
		t.Fatalf("Accounts: %v", err)
	}
	if len(accounts) != 1 {
		t.Fatalf("expected 1 account, got %d", len(accounts))
	}
	if accounts[0].ID != id {
		t.Fatalf("the account id should be %d, got %d", id, accounts[0].ID)
	}

	code, remain, err := accounts[0].Code(nowFn())
	if err != nil {
		t.Fatalf("Code: %v", err)
	}
	if len(code) != 6 {
		t.Fatalf("the code should have 6 digits, got %q", code)
	}
	if remain < 1 || remain > 30 {
		t.Fatalf("the remaining time should be between 1 and 30, got %d", remain)
	}

	// Locking must wipe the key and refuse further reads.
	vault.Lock()
	if vault.Unlocked() {
		t.Fatal("the vault should be locked")
	}
	if _, err := store.Accounts(); err == nil {
		t.Fatal("reading accounts while locked must fail")
	}

	// The vault must still be openable with the password afterwards.
	if err := vault.Unlock("a good password"); err != nil {
		t.Fatalf("Unlock after lock: %v", err)
	}
	accounts, err = store.Accounts()
	if err != nil {
		t.Fatalf("Accounts after unlock: %v", err)
	}
	if len(accounts) != 1 || accounts[0].Secret != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("the account did not survive the lock: %+v", accounts)
	}
}

// TestSmokeWrongPasswordIsRejected makes sure a wrong password never opens
// the vault.
func TestSmokeWrongPasswordIsRejected(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault.db")
	store, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer store.Close()
	if err := store.Initialize("the right password"); err != nil {
		t.Fatalf("Initialize: %v", err)
	}

	vault := NewVault(VaultOptions{Store: store})
	if err := vault.Unlock("the wrong password"); err == nil {
		t.Fatal("a wrong password must not unlock the vault")
	}
	if vault.Unlocked() {
		t.Fatal("the vault should stay locked")
	}
}

// TestSmokeVaultFileHasNoSecret makes sure the vault file on disk never
// holds a secret in clear text.
func TestSmokeVaultFileHasNoSecret(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vault.db")
	store, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := store.Initialize("a good password"); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	const secret = "JBSWY3DPEHPK3PXP"
	if _, err := store.Add(Account{
		Name: "GitHub", Type: TypeTOTP, Secret: secret,
	}); err != nil {
		t.Fatalf("Add: %v", err)
	}
	store.Close()

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if contains(raw, secret) {
		t.Fatal("the vault file contains the secret in clear text")
	}
	if contains(raw, "a good password") {
		t.Fatal("the vault file contains the password in clear text")
	}
}

package core

import (
	"path/filepath"
	"testing"
)

func newTestStore(t *testing.T) (*Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "vault.db")
	store, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	return store, path
}

// openStore opens a store that is closed when the test ends. Windows keeps
// the file locked while the handle is open, so every handle has to be
// released before the temporary directory is removed.
func openStore(t *testing.T, path string) *Store {
	t.Helper()
	store, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { store.Close() })
	return store
}

func TestStoreInitializeAndUnlock(t *testing.T) {
	store, path := newTestStore(t)

	if store.Initialized() {
		t.Fatal("a fresh store should not be initialized")
	}

	if err := store.Initialize("a good password"); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if !store.Initialized() {
		t.Fatal("the store should be initialized")
	}
	if !store.Unlocked() {
		t.Fatal("the store should be unlocked after initialization")
	}

	// A second initialization must be refused.
	if err := store.Initialize("a good password"); err == nil {
		t.Fatal("initializing twice must fail")
	}

	// Reopen and unlock with the right password.
	reopened := openStore(t, path)
	if err := reopened.Unlock("a good password"); err != nil {
		t.Fatalf("Unlock: %v", err)
	}
	if !reopened.Unlocked() {
		t.Fatal("the store should be unlocked")
	}

	if err := reopened.Unlock("the wrong password"); err == nil {
		t.Fatal("unlocking with a wrong password must fail")
	}
}

func TestStoreRejectsShortPassword(t *testing.T) {
	store, _ := newTestStore(t)
	if err := store.Initialize("short"); err == nil {
		t.Fatal("a password shorter than 8 characters must be rejected")
	}
}

func TestStoreAccountsRoundTrip(t *testing.T) {
	_, path := newTestStore(t)
	created := openStore(t, path)
	if err := created.Initialize("a good password"); err != nil {
		t.Fatalf("Initialize: %v", err)
	}

	accounts := []Account{
		{
			Name: "GitHub", Account: "alice@example.com", Issuer: "GitHub",
			Type: TypeTOTP, Secret: "JBSWY3DPEHPK3PXP", Tags: []string{"work", "code"},
		},
		{
			Name: "AWS", Account: "ops", Issuer: "AWS",
			Type: TypeTOTP, Secret: "KRSXG5CTMVRXEZLUKRSXG5CTMVRXEZLU",
		},
	}
	for _, a := range accounts {
		id, err := created.Add(a)
		if err != nil {
			t.Fatalf("Add: %v", err)
		}
		if id <= 0 {
			t.Fatalf("Add should return a positive id, got %d", id)
		}
	}

	if created.Count() != 2 {
		t.Fatalf("expected 2 accounts, got %d", created.Count())
	}

	// Reopen and check that the secrets survived the round trip.
	reopened := openStore(t, path)
	if err := reopened.Unlock("a good password"); err != nil {
		t.Fatalf("Unlock: %v", err)
	}

	got, err := reopened.Accounts()
	if err != nil {
		t.Fatalf("Accounts: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 accounts, got %d", len(got))
	}
	byName := map[string]Account{}
	for _, a := range got {
		byName[a.Name] = a
	}
	github, ok := byName["GitHub"]
	if !ok {
		t.Fatal("the GitHub account is missing")
	}
	if github.Secret != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("the secret did not survive: %q", github.Secret)
	}
	if len(github.Tags) != 2 || github.Tags[0] != "work" || github.Tags[1] != "code" {
		t.Fatalf("the tags did not survive: %v", github.Tags)
	}
}

// TestStoreSecretIsEncryptedAtRest checks that the database file does not
// contain the plaintext secret.
func TestStoreSecretIsEncryptedAtRest(t *testing.T) {
	_, path := newTestStore(t)
	created := openStore(t, path)
	if err := created.Initialize("a good password"); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	const secret = "JBSWY3DPEHPK3PXP"
	if _, err := created.Add(Account{
		Name: "GitHub", Account: "alice", Issuer: "GitHub",
		Type: TypeTOTP, Secret: secret,
	}); err != nil {
		t.Fatalf("Add: %v", err)
	}

	rows, err := created.db.Query("select secret from " + tableAccount)
	if err != nil {
		t.Fatalf("query: %v", err)
	}
	defer rows.Close()
	for rows.Next() {
		var stored string
		if err := rows.Scan(&stored); err != nil {
			t.Fatalf("scan: %v", err)
		}
		if stored == secret {
			t.Fatal("the secret is stored in clear text")
		}
	}
}

func TestStoreUpdateAndDelete(t *testing.T) {
	_, path := newTestStore(t)
	created := openStore(t, path)
	if err := created.Initialize("a good password"); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	id, err := created.Add(Account{
		Name: "GitHub", Account: "alice", Issuer: "GitHub",
		Type: TypeTOTP, Secret: "JBSWY3DPEHPK3PXP",
	})
	if err != nil {
		t.Fatalf("Add: %v", err)
	}

	if err := created.Update(Account{
		ID: id, Name: "GitHub (work)", Account: "alice", Issuer: "GitHub",
		Tags: []string{"work"},
	}); err != nil {
		t.Fatalf("Update: %v", err)
	}

	accounts, err := created.Accounts()
	if err != nil {
		t.Fatalf("Accounts: %v", err)
	}
	if accounts[0].Name != "GitHub (work)" {
		t.Fatalf("the name was not updated: %q", accounts[0].Name)
	}
	// An update without a secret must keep the stored one.
	if accounts[0].Secret != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("the secret should be preserved, got %q", accounts[0].Secret)
	}

	if err := created.Delete(id); err != nil {
		t.Fatalf("Delete: %v", err)
	}
	if created.Count() != 0 {
		t.Fatalf("expected 0 accounts after delete, got %d", created.Count())
	}
}

func TestStoreLockWipesKey(t *testing.T) {
	_, path := newTestStore(t)
	created := openStore(t, path)
	if err := created.Initialize("a good password"); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	created.Lock()

	if created.Unlocked() {
		t.Fatal("the store should be locked")
	}
	if _, err := created.Accounts(); err == nil {
		t.Fatal("reading accounts while locked must fail")
	}
}

func TestStoreOpenUninitialized(t *testing.T) {
	store, _ := newTestStore(t)
	if store.Initialized() {
		t.Fatal("a fresh store should not be initialized")
	}
	if err := store.Unlock("anything"); err != ErrNotInitialized {
		t.Fatalf("unlocking an uninitialized store should report ErrNotInitialized, got %v", err)
	}
}

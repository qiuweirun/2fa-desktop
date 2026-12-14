package service

import (
	"path/filepath"
	"testing"

	"github.com/qiuweirun/2fa-desktop/internal/core"
)

func newTestVaultService(t *testing.T) (*VaultService, *core.Store) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "vault.db")
	store, err := core.Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	vault := core.NewVault(core.VaultOptions{Store: store})
	return NewVaultService(vault), store
}

// TestStatusOnFreshVault makes sure a fresh installation reports that it
// is not initialized, which is what makes the frontend show the setup
// screen instead of the unlock screen.
func TestStatusOnFreshVault(t *testing.T) {
	svc, _ := newTestVaultService(t)

	status := svc.Status()
	if status.Initialized {
		t.Fatal("a fresh vault must not report as initialized")
	}
	if status.Unlocked {
		t.Fatal("a fresh vault must not report as unlocked")
	}
}

// TestSetupInitializesTheVault checks the first-run flow: setup creates the
// vault, leaves it unlocked and reports the new state.
func TestSetupInitializesTheVault(t *testing.T) {
	svc, store := newTestVaultService(t)

	if err := svc.Setup("a good password"); err != nil {
		t.Fatalf("Setup: %v", err)
	}

	status := svc.Status()
	if !status.Initialized {
		t.Fatal("the vault must report as initialized after setup")
	}
	if !status.Unlocked {
		t.Fatal("the vault must be unlocked after setup")
	}
	if !store.Unlocked() {
		t.Fatal("the store must be unlocked after setup")
	}

	// The account list must be reachable straight away.
	list, err := NewEntryService(svc.vault).List()
	if err != nil {
		t.Fatalf("List: %v", err)
	}
	if len(list) != 0 {
		t.Fatalf("a fresh vault should have no accounts, got %d", len(list))
	}
}

// TestSetupTwiceIsRejected makes sure a second setup cannot overwrite an
// existing vault.
func TestSetupTwiceIsRejected(t *testing.T) {
	svc, _ := newTestVaultService(t)

	if err := svc.Setup("a good password"); err != nil {
		t.Fatalf("Setup: %v", err)
	}
	if err := svc.Setup("another password"); err == nil {
		t.Fatal("setting up twice must be refused")
	}
}

// TestUnlockOnFreshVaultReportsAClearError makes sure the failure is
// understandable instead of a raw internal error.
func TestUnlockOnFreshVaultReportsAClearError(t *testing.T) {
	svc, _ := newTestVaultService(t)

	err := svc.Unlock("a good password")
	if err == nil {
		t.Fatal("unlocking a vault that does not exist must fail")
	}
	if err != core.ErrNotInitialized {
		t.Fatalf("the error should be ErrNotInitialized, got %v", err)
	}
}

// TestSetupRejectsShortPassword checks the length rule reaches the
// service layer.
func TestSetupRejectsShortPassword(t *testing.T) {
	svc, _ := newTestVaultService(t)

	if err := svc.Setup("short"); err == nil {
		t.Fatal("a short password must be rejected")
	}
	if svc.Status().Initialized {
		t.Fatal("a rejected setup must not initialize the vault")
	}
}

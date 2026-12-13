package service

import (
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/qiuweirun/2fa-desktop/internal/core"
)

// memClipboard is an in-memory clipboard for the tests.
type memClipboard struct {
	mu   sync.Mutex
	text string
}

func (m *memClipboard) SetText(text string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.text = text
	return true
}

func (m *memClipboard) Text() (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.text, true
}

func newTestCodeService(t *testing.T) (*CodeService, *memClipboard) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "vault.db")
	store, err := core.Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	if err := store.Initialize("a good password"); err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	t.Cleanup(func() { store.Close() })

	vault := core.NewVault(core.VaultOptions{Store: store})
	if err := vault.Unlock("a good password"); err != nil {
		t.Fatalf("Unlock: %v", err)
	}

	if _, err := store.Add(core.Account{
		Name: "GitHub", Account: "alice", Issuer: "GitHub",
		Type: core.TypeTOTP, Secret: "JBSWY3DPEHPK3PXP", Digit: 6, Period: 30,
	}); err != nil {
		t.Fatalf("Add: %v", err)
	}

	clipboard := &memClipboard{}
	return NewCodeService(vault, clipboard), clipboard
}

func TestCopyCode(t *testing.T) {
	svc, clipboard := newTestCodeService(t)

	accounts, err := svc.vault.Store().Accounts()
	if err != nil {
		t.Fatalf("Accounts: %v", err)
	}
	if len(accounts) != 1 {
		t.Fatalf("expected 1 account, got %d", len(accounts))
	}

	code, err := svc.Copy(accounts[0].ID)
	if err != nil {
		t.Fatalf("Copy: %v", err)
	}
	if len(code) != 6 {
		t.Fatalf("the code should have 6 digits, got %q", code)
	}

	got, _ := clipboard.Text()
	if got != code {
		t.Fatalf("the clipboard should hold the code, got %q", got)
	}
}

func TestCopyLatest(t *testing.T) {
	svc, clipboard := newTestCodeService(t)

	code, err := svc.CopyLatest()
	if err != nil {
		t.Fatalf("CopyLatest: %v", err)
	}
	got, _ := clipboard.Text()
	if got != code {
		t.Fatalf("the clipboard should hold the code, got %q", got)
	}
}

func TestCopyOnLockedVault(t *testing.T) {
	svc, _ := newTestCodeService(t)
	svc.vault.Lock()

	if _, err := svc.Copy(1); err == nil {
		t.Fatal("copying while locked must fail")
	}
	if _, err := svc.CopyLatest(); err == nil {
		t.Fatal("copying while locked must fail")
	}
}

// TestClipboardIsClearedAfterTheDelay checks the automatic wipe.
func TestClipboardIsClearedAfterTheDelay(t *testing.T) {
	svc, clipboard := newTestCodeService(t)
	svc.clearAfter = 30 * time.Millisecond

	if _, err := svc.CopyLatest(); err != nil {
		t.Fatalf("CopyLatest: %v", err)
	}
	if got, _ := clipboard.Text(); got == "" {
		t.Fatal("the clipboard should hold the code right after copying")
	}

	time.Sleep(time.Millisecond * 120)
	if got, _ := clipboard.Text(); got != "" {
		t.Fatalf("the clipboard should have been cleared, got %q", got)
	}
}

// TestClipboardIsNotClearedWhenChanged makes sure a wipe does not destroy
// something the user copied in the meantime.
func TestClipboardIsNotClearedWhenChanged(t *testing.T) {
	svc, clipboard := newTestCodeService(t)
	svc.clearAfter = 30 * time.Millisecond

	if _, err := svc.CopyLatest(); err != nil {
		t.Fatalf("CopyLatest: %v", err)
	}
	// The user copies something else before the timer fires.
	clipboard.SetText("something else")

	time.Sleep(time.Millisecond * 120)
	if got, _ := clipboard.Text(); got != "something else" {
		t.Fatalf("the clipboard should not have been touched, got %q", got)
	}
}

func TestClearClipboard(t *testing.T) {
	svc, clipboard := newTestCodeService(t)

	if _, err := svc.CopyLatest(); err != nil {
		t.Fatalf("CopyLatest: %v", err)
	}
	svc.ClearClipboard()

	if got, _ := clipboard.Text(); got != "" {
		t.Fatalf("the clipboard should be empty, got %q", got)
	}
}

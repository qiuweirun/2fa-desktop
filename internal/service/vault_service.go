// Package service exposes the core vault to the frontend.
//
// This is the only place where the two worlds meet, and it enforces one
// rule: a secret never crosses the boundary. The frontend receives codes,
// names and remaining seconds, never the shared secret itself.
package service

import (
	"errors"
	"fmt"
	"time"

	"github.com/qiuweirun/2fa-desktop/internal/core"
)

// VaultService manages the unlock state of the vault.
type VaultService struct {
	vault *core.Vault
}

// NewVaultService creates a VaultService.
func NewVaultService(vault *core.Vault) *VaultService {
	return &VaultService{vault: vault}
}

// Status describes whether the vault is open.
type Status struct {
	Initialized bool `json:"initialized"`
	Unlocked    bool `json:"unlocked"`
}

// Status returns the current state of the vault.
func (s *VaultService) Status() Status {
	return Status{
		Initialized: s.vault.Store().Initialized(),
		Unlocked:    s.vault.Unlocked(),
	}
}

// Setup creates the vault with a master password. It is only valid on a
// fresh installation.
//
// The vault is unlocked and a session is created, so the user does not
// have to type the password again on the next start.
func (s *VaultService) Setup(password string) error {
	if s.vault.Store().Initialized() {
		return errors.New("the vault already exists")
	}
	if err := s.vault.Store().Initialize(password); err != nil {
		return err
	}
	return s.vault.StartSession()
}

// Unlock opens the vault with the master password.
func (s *VaultService) Unlock(password string) error {
	return s.vault.Unlock(password)
}

// UnlockWithToken opens the vault with the cached unlock token, without
// asking for the password.
func (s *VaultService) UnlockWithToken() error {
	return s.vault.UnlockWithToken()
}

// Lock closes the vault and wipes the key from memory.
func (s *VaultService) Lock() {
	s.vault.Lock()
}

// ForgetSession removes the cached unlock token, so the password is asked
// again on the next start.
func (s *VaultService) ForgetSession() {
	s.vault.ForgetSession()
}

// SetIdleTimeout configures the automatic lock.
func (s *VaultService) SetIdleTimeout(minutes int) {
	if minutes <= 0 {
		s.vault.SetIdleTimeout(0)
		return
	}
	s.vault.SetIdleTimeout(time.Duration(minutes) * time.Minute)
}

// ---------------------------------------------------------------------------
// Entries
// ---------------------------------------------------------------------------

// Entry is the view of an account the frontend receives.
//
// It deliberately carries no secret: only the current code and the time it
// stays valid.
type Entry struct {
	ID      int64    `json:"id"`
	Name    string   `json:"name"`
	Account string   `json:"account"`
	Issuer  string   `json:"issuer"`
	Type    string   `json:"type"`
	Code    string   `json:"code"`
	Remain  int      `json:"remain"`
	Tags    []string `json:"tags"`
	// Supported reports whether the account type can be displayed.
	Supported bool `json:"supported"`
}

// EntryService manages the accounts.
type EntryService struct {
	vault *core.Vault
	// now can be replaced in the tests.
	now func() time.Time
}

// NewEntryService creates an EntryService.
func NewEntryService(vault *core.Vault) *EntryService {
	return &EntryService{vault: vault, now: time.Now}
}

// List returns every account with its current code.
func (s *EntryService) List() ([]Entry, error) {
	if !s.vault.Unlocked() {
		return nil, errors.New("the vault is locked")
	}
	accounts, err := s.vault.Store().Accounts()
	if err != nil {
		return nil, err
	}
	now := s.now()
	out := make([]Entry, 0, len(accounts))
	for _, a := range accounts {
		entry := Entry{
			ID:        a.ID,
			Name:      a.Name,
			Account:   a.Account,
			Issuer:    a.Issuer,
			Type:      string(a.Type),
			Tags:      a.Tags,
			Supported: a.Type == core.TypeTOTP,
		}
		if entry.Supported {
			code, remain, err := a.Code(now)
			if err != nil {
				return nil, err
			}
			entry.Code = code
			entry.Remain = remain
		}
		out = append(out, entry)
	}
	return out, nil
}

// Add stores an account parsed from an otpauth:// URI.
func (s *EntryService) Add(uri string) (int64, error) {
	if !s.vault.Unlocked() {
		return 0, errors.New("the vault is locked")
	}
	parsed, err := core.ParseOTPAuthURI(uri)
	if err != nil {
		return 0, err
	}
	return s.addParsed(parsed)
}

// AddBatch stores several accounts from newline separated URIs.
//
// It reports how many accounts were stored and the first error it hit, so
// a partial import is still useful to the user.
func (s *EntryService) AddBatch(text string) (int, error) {
	if !s.vault.Unlocked() {
		return 0, errors.New("the vault is locked")
	}
	entries, count, err := core.ParseOTPAuthURIs(text)
	for _, parsed := range entries {
		if _, addErr := s.addParsed(parsed); addErr != nil {
			return count, addErr
		}
	}
	if err != nil {
		return count, err
	}
	return count, nil
}

func (s *EntryService) addParsed(parsed core.ParsedEntry) (int64, error) {
	account := core.Account{
		Name:    parsed.Name,
		Account: parsed.Account,
		Issuer:  parsed.Issuer,
		Type:    parsed.Type,
		Secret:  parsed.Secret,
		Counter: parsed.Counter,
		Digit:   parsed.Digit,
		Period:  parsed.Period,
	}
	if account.Name == "" {
		account.Name = account.Issuer
	}
	if account.Name == "" {
		account.Name = account.Account
	}
	return s.vault.Store().Add(account)
}

// Update changes the mutable fields of an account.
func (s *EntryService) Update(id int64, name, account, issuer string, tags []string) error {
	if !s.vault.Unlocked() {
		return errors.New("the vault is locked")
	}
	return s.vault.Store().Update(core.Account{
		ID:      id,
		Name:    name,
		Account: account,
		Issuer:  issuer,
		Tags:    tags,
	})
}

// Delete removes an account.
func (s *EntryService) Delete(id int64) error {
	if !s.vault.Unlocked() {
		return errors.New("the vault is locked")
	}
	return s.vault.Store().Delete(id)
}

// ---------------------------------------------------------------------------
// Backup
// ---------------------------------------------------------------------------

// BackupService exports and imports the encrypted backup file.
type BackupService struct {
	vault *core.Vault
}

// NewBackupService creates a BackupService.
func NewBackupService(vault *core.Vault) *BackupService {
	return &BackupService{vault: vault}
}

// Export writes an encrypted backup to the given path.
func (s *BackupService) Export(path, passphrase string) error {
	if !s.vault.Unlocked() {
		return errors.New("the vault is locked")
	}
	accounts, err := s.vault.Store().Accounts()
	if err != nil {
		return err
	}
	return core.ExportBackup(path, passphrase, accounts)
}

// Import reads an encrypted backup and adds its accounts to the vault.
func (s *BackupService) Import(path, passphrase string) (int, error) {
	if !s.vault.Unlocked() {
		return 0, errors.New("the vault is locked")
	}
	accounts, err := core.ImportBackup(path, passphrase)
	if err != nil {
		return 0, err
	}
	count := 0
	for _, a := range accounts {
		if _, err := s.vault.Store().Add(a); err != nil {
			return count, fmt.Errorf("imported %d accounts before the error: %w", count, err)
		}
		count++
	}
	return count, nil
}

package core

import (
	"crypto/hkdf"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/crypto/argon2"
)

// Keyring names used to cache the unlock token in the operating system
// keyring.
const (
	keyringService = "2fa-desktop"
	keyringUser    = "unlock-token"
)

// Session describes an unlocked session that survives a restart.
type Session struct {
	// Token proves the session was created by a successful unlock.
	Token string `json:"token"`
	// WrappedDEK is the data key wrapped under the session key.
	WrappedDEK string `json:"wrapped_dek"`
	// ExpiresAt is when the session stops being valid.
	ExpiresAt time.Time `json:"expires_at"`
	// CreatedAt is when the session was created.
	CreatedAt time.Time `json:"created_at"`
}

// Keyring is the operating system credential store. It is an interface so
// the core package stays testable and so a missing keyring degrades
// gracefully.
type Keyring interface {
	Get(service, user string) (string, error)
	Set(service, user, secret string) error
	Delete(service, user string) error
}

// Vault is the application-facing entry point of the core package.
//
// It owns the store, the session handling and the automatic locking.
type Vault struct {
	store   *Store
	session Session

	keyring    Keyring
	sessionTTL time.Duration
	// idleTimeout is how long the vault may stay untouched before it locks
	// itself. Zero disables the timeout.
	idleTimeout time.Duration

	lastActivity time.Time
}

// VaultOptions configures a Vault.
type VaultOptions struct {
	// Store is the encrypted account database.
	Store *Store
	// Keyring caches the unlock token so the user is not asked for the
	// password on every start. It may be nil.
	Keyring Keyring
	// SessionTTL is how long an unlock stays valid. Defaults to 7 days.
	SessionTTL time.Duration
	// IdleTimeout is how long the vault may stay idle before locking
	// itself. Zero disables it.
	IdleTimeout time.Duration
}

// NewVault creates a Vault.
func NewVault(opts VaultOptions) *Vault {
	if opts.SessionTTL <= 0 {
		opts.SessionTTL = 7 * 24 * time.Hour
	}
	return &Vault{
		store:       opts.Store,
		keyring:     opts.Keyring,
		sessionTTL:  opts.SessionTTL,
		idleTimeout: opts.IdleTimeout,
	}
}

// Store returns the underlying store.
func (v *Vault) Store() *Store { return v.store }

// SetIdleTimeout configures the automatic lock.
func (v *Vault) SetIdleTimeout(d time.Duration) { v.idleTimeout = d }

// Touch records activity, resetting the idle timer.
func (v *Vault) Touch() { v.lastActivity = time.Now() }

// Expired reports whether the vault should lock itself because of inactivity.
func (v *Vault) Expired() bool {
	if v.idleTimeout <= 0 || !v.store.Unlocked() {
		return false
	}
	if v.lastActivity.IsZero() {
		return false
	}
	return time.Since(v.lastActivity) > v.idleTimeout
}

// Unlock verifies the password, unlocks the store and creates a session.
//
// A failed attempt leaves the vault locked, so a wrong password can never
// end up with an open vault.
func (v *Vault) Unlock(password string) error {
	if err := v.store.Unlock(password); err != nil {
		v.store.Lock()
		return err
	}
	v.Touch()
	return v.StartSession()
}

// VerifyMasterPassword checks the master password of the vault.
//
// The vault is usually already unlocked when this is called, so the
// password is checked against the stored verifier instead of unlocking
// anything. The check runs the same key derivation as the unlock, so it
// is slow to attack, and that is the point: it is the second lock in
// front of the secrets, and it is asked for before they leave the
// program in a readable form.
func (v *Vault) VerifyMasterPassword(password string) error {
	if !v.store.Initialized() {
		return errors.New("core: the vault is not initialized")
	}
	ok, err := VerifyPassword(password, v.store.Verifier())
	if err != nil {
		return err
	}
	if !ok {
		return ErrInvalidPassword
	}
	return nil
}

// UnlockWithToken unlocks the store using a token previously cached in the
// system keyring, bypassing the password.
//
// A failed attempt leaves the vault locked.
func (v *Vault) UnlockWithToken() error {
	if v.keyring == nil {
		return errors.New("core: no keyring available")
	}
	raw, err := v.keyring.Get(keyringService, keyringUser)
	if err != nil || raw == "" {
		return errors.New("core: no unlock token stored")
	}
	var session Session
	if err := json.Unmarshal([]byte(raw), &session); err != nil {
		return fmt.Errorf("core: parse unlock token: %w", err)
	}
	if time.Now().After(session.ExpiresAt) {
		_ = v.keyring.Delete(keyringService, keyringUser)
		return errors.New("core: unlock token expired")
	}
	sessionKey, err := DeriveSessionKey(v.store.Verifier())
	if err != nil {
		return err
	}
	dek, err := UnwrapSessionDEK(session.WrappedDEK, sessionKey)
	if err != nil {
		return fmt.Errorf("core: unwrap session key: %w", err)
	}
	v.store.dek = dek
	v.session = session
	v.Touch()
	return nil
}

// Lock locks the vault, wiping the key from memory.
//
// The cached unlock token stays in the system keyring on purpose: that is
// what lets the user open the vault again without typing the password.
// ForgetSession removes it for good.
func (v *Vault) Lock() {
	v.store.Lock()
	v.session = Session{}
}

// ForgetSession removes the cached unlock token, so the next start asks for
// the master password again.
func (v *Vault) ForgetSession() {
	v.session = Session{}
	if v.keyring != nil {
		_ = v.keyring.Delete(keyringService, keyringUser)
	}
}

// StartSession builds a session for the unlocked vault and caches it in the
// keyring, so the next start does not ask for the password again.
func (v *Vault) StartSession() error {
	sessionKey, err := DeriveSessionKey(v.store.Verifier())
	if err != nil {
		return err
	}
	wrapped, err := WrapSessionDEK(v.store.DEK(), sessionKey)
	if err != nil {
		return err
	}
	token, err := RandomHex(32)
	if err != nil {
		return err
	}
	now := time.Now()
	v.session = Session{
		Token:      token,
		WrappedDEK: wrapped,
		CreatedAt:  now,
		ExpiresAt:  now.Add(v.sessionTTL),
	}
	if v.keyring != nil {
		raw, err := json.Marshal(v.session)
		if err != nil {
			return err
		}
		// A failure here is not fatal: the user simply types the password
		// again next time.
		_ = v.keyring.Set(keyringService, keyringUser, string(raw))
	}
	return nil
}

// Unlocked reports whether the vault is open.
func (v *Vault) Unlocked() bool { return v.store.Unlocked() }

// Session returns the current session.
func (v *Vault) Session() Session { return v.session }

// ---------------------------------------------------------------------------
// Backup
// ---------------------------------------------------------------------------

// backupHeader marks a backup file and its version.
const backupHeader = "2FABAK1"

// Backup is the plaintext structure of an exported vault.
type Backup struct {
	Version  int             `json:"version"`
	Exported time.Time       `json:"exported"`
	Accounts []BackupAccount `json:"accounts"`
}

// ExportBackup encrypts the whole vault with a passphrase and writes it to
// a file.
//
// The format is: header, salt, nonce, then an AES-256-GCM ciphertext whose
// additional data is the header and the salt. The salt travels with the file
// so the importer can derive the same key, and it is bound into the
// additional data so it cannot be swapped without invalidating the file.
func ExportBackup(path, passphrase string, accounts []Account) error {
	if len(passphrase) < 8 {
		return errors.New("core: backup passphrase must be at least 8 characters")
	}
	salt, err := RandomBytes(16)
	if err != nil {
		return err
	}
	payload, err := json.Marshal(Backup{
		Version:  1,
		Exported: time.Now(),
		Accounts: toBackupAccounts(accounts),
	})
	if err != nil {
		return fmt.Errorf("core: marshal backup: %w", err)
	}

	kek, err := deriveBackupKey(passphrase, salt)
	if err != nil {
		return err
	}
	nonce, err := RandomBytes(12)
	if err != nil {
		return err
	}
	sealed, err := sealWithNonce(payload, kek, nonce, []byte(backupHeader+string(salt)))
	if err != nil {
		return err
	}

	out := append([]byte(backupHeader), salt...)
	out = append(out, nonce...)
	out = append(out, sealed...)
	if err := os.WriteFile(path, out, 0o600); err != nil {
		return fmt.Errorf("core: write backup: %w", err)
	}
	return nil
}

// ImportBackup reads an encrypted backup and returns its accounts.
func ImportBackup(path, passphrase string) ([]Account, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("core: read backup: %w", err)
	}
	if len(raw) < len(backupHeader)+16+12 {
		return nil, errors.New("core: backup file is truncated")
	}
	if string(raw[:len(backupHeader)]) != backupHeader {
		return nil, errors.New("core: not a 2fa-desktop backup file")
	}
	offset := len(backupHeader)
	salt := raw[offset : offset+16]
	offset += 16
	nonce := raw[offset : offset+12]
	offset += 12
	ciphertext := raw[offset:]

	kek, err := deriveBackupKey(passphrase, salt)
	if err != nil {
		return nil, err
	}
	payload, err := openWithNonce(ciphertext, kek, nonce, []byte(backupHeader+string(salt)))
	if err != nil {
		return nil, errors.New("core: wrong passphrase or corrupted backup")
	}
	var backup Backup
	if err := json.Unmarshal(payload, &backup); err != nil {
		return nil, fmt.Errorf("core: parse backup: %w", err)
	}
	return fromBackupAccounts(backup.Accounts), nil
}

// toBackupAccounts converts accounts into their serializable form.
func toBackupAccounts(accounts []Account) []BackupAccount {
	out := make([]BackupAccount, 0, len(accounts))
	for _, a := range accounts {
		out = append(out, a.ToBackup())
	}
	return out
}

// fromBackupAccounts converts backup entries back into accounts.
func fromBackupAccounts(list []BackupAccount) []Account {
	out := make([]Account, 0, len(list))
	for _, b := range list {
		out = append(out, b.FromBackup())
	}
	return out
}

// deriveBackupKey derives the backup encryption key from a passphrase and
// the salt stored in the file. Both sides must use the same salt.
func deriveBackupKey(passphrase string, salt []byte) ([]byte, error) {
	master := argon2.IDKey([]byte(passphrase), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	key, err := hkdf.Key(sha256.New, master[verifierLen:], nil, labelKEK, 32)
	if err != nil {
		return nil, fmt.Errorf("core: derive backup key: %w", err)
	}
	return key, nil
}

// DefaultDataDir returns the directory the vault and its session file live
// in.
func DefaultDataDir() (string, error) {
	base, err := os.UserConfigDir()
	if err != nil {
		home, herr := os.UserHomeDir()
		if herr != nil {
			return "", fmt.Errorf("core: locate data dir: %w", err)
		}
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "2fa-desktop"), nil
}

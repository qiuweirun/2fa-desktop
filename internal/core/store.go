package core

import (
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	_ "modernc.org/sqlite"
)

const (
	tableMeta    = "meta"
	tableAccount = "account"
)

// ErrNotInitialized is returned when no vault exists yet.
var ErrNotInitialized = errors.New("core: vault not initialized")

// Store is the encrypted account database.
//
// The database holds the password verifier and the wrapped data key; every
// secret is encrypted with the data key before it reaches a row.
type Store struct {
	db *sql.DB

	// verifier is the stored password verifier.
	verifier string
	// wrappedDEK is the data key encrypted under the key-encryption key.
	wrappedDEK string
	// dek is the decrypted data key. It is only set while the vault is
	// unlocked.
	dek []byte
}

// Open opens the vault database at path, creating the schema if needed.
//
// An empty database opens successfully; Initialized then reports false.
// Use ErrNotInitialized only to signal that a vault is required but absent.
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("core: open database: %w", err)
	}
	// A single writer avoids SQLITE_BUSY under concurrent UI calls.
	db.SetMaxOpenConns(1)
	s := &Store{db: db}
	if err := s.ensureSchema(); err != nil {
		db.Close()
		return nil, err
	}
	if err := s.loadMeta(); err != nil {
		db.Close()
		return nil, err
	}
	return s, nil
}

// Close releases the database handle.
func (s *Store) Close() error { return s.db.Close() }

func (s *Store) ensureSchema() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS meta (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS account (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			name TEXT NOT NULL,
			account TEXT NOT NULL DEFAULT '',
			issuer TEXT NOT NULL DEFAULT '',
			type TEXT NOT NULL DEFAULT 'totp',
			secret TEXT NOT NULL,
			tags TEXT NOT NULL DEFAULT '',
			counter INTEGER NOT NULL DEFAULT 0,
			digit INTEGER NOT NULL DEFAULT 6,
			period INTEGER NOT NULL DEFAULT 30,
			created TEXT NOT NULL
		);`,
		`CREATE INDEX IF NOT EXISTS idx_account_issuer ON account(issuer);`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("core: create schema: %w", err)
		}
	}
	return nil
}

func (s *Store) loadMeta() error {
	row := s.db.QueryRow("select value from "+tableMeta+" where key = ?", "verifier")
	var verifier string
	err := row.Scan(&verifier)
	if errors.Is(err, sql.ErrNoRows) {
		// An empty database is valid, it just has no vault yet.
		return nil
	}
	if err != nil {
		return fmt.Errorf("core: load meta: %w", err)
	}
	s.verifier = verifier

	row = s.db.QueryRow("select value from "+tableMeta+" where key = ?", "wrapped_dek")
	var wrapped string
	if err := row.Scan(&wrapped); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("core: load meta: %w", err)
	}
	s.wrappedDEK = wrapped
	return nil
}

func (s *Store) setMeta(key, value string) error {
	_, err := s.db.Exec("INSERT INTO "+tableMeta+"(key,value) values(?,?) "+
		"ON CONFLICT(key) DO UPDATE SET value = excluded.value", key, value)
	return err
}

// Initialized reports whether a vault exists.
func (s *Store) Initialized() bool { return s.verifier != "" }

// Initialize creates a new vault protected by the given password.
//
// The data key is generated at random and stored wrapped under the
// key-encryption key, so the password is never stored in any recoverable
// form.
func (s *Store) Initialize(password string) error {
	if len(password) < 8 {
		return errors.New("core: password must be at least 8 characters")
	}
	if s.Initialized() {
		return errors.New("core: vault already initialized")
	}
	verifier, kek, err := DeriveCredential(password)
	if err != nil {
		return err
	}
	dek, err := RandomBytes(32)
	if err != nil {
		return err
	}
	wrapped, err := WrapMasterKey(dek, kek)
	if err != nil {
		return err
	}
	if err := s.setMeta("verifier", verifier); err != nil {
		return err
	}
	if err := s.setMeta("wrapped_dek", wrapped); err != nil {
		return err
	}
	if err := s.setMeta("created_at", time.Now().Format(time.RFC3339)); err != nil {
		return err
	}
	s.verifier = verifier
	s.wrappedDEK = wrapped
	s.dek = dek
	return nil
}

// Initialize opens the vault at path and creates it with the given
// password.
func Initialize(path, password string) (*Store, error) {
	s, err := Open(path)
	if err != nil {
		return nil, err
	}
	if err := s.Initialize(password); err != nil {
		s.Close()
		return nil, err
	}
	return s, nil
}

// Unlock verifies the password and decrypts the data key.
//
// A failed attempt leaves the store locked.
func (s *Store) Unlock(password string) error {
	if !s.Initialized() {
		return ErrNotInitialized
	}
	ok, kek, err := UnlockCredential(password, s.verifier)
	if err != nil {
		s.Lock()
		return err
	}
	if !ok {
		s.Lock()
		return ErrInvalidPassword
	}
	dek, err := UnwrapMasterKey(s.wrappedDEK, kek)
	if err != nil {
		s.Lock()
		return err
	}
	s.dek = dek
	return nil
}

// Lock wipes the data key from memory.
func (s *Store) Lock() {
	for i := range s.dek {
		s.dek[i] = 0
	}
	s.dek = nil
}

// Unlocked reports whether the vault is currently unlocked.
func (s *Store) Unlocked() bool { return len(s.dek) > 0 }

// Verifier returns the stored password verifier.
func (s *Store) Verifier() string { return s.verifier }

// WrappedDEK returns the wrapped data key, for the session store.
func (s *Store) WrappedDEK() string { return s.wrappedDEK }

// DEK returns the decrypted data key. It returns nil while locked.
func (s *Store) DEK() []byte { return s.dek }

// Accounts returns every account with its secret decrypted.
func (s *Store) Accounts() ([]Account, error) {
	if !s.Unlocked() {
		return nil, errors.New("core: vault is locked")
	}
	rows, err := s.db.Query("select id,name,account,issuer,type,secret,tags,counter,digit,period,created " +
		"from " + tableAccount + " order by issuer, name, id")
	if err != nil {
		return nil, fmt.Errorf("core: query accounts: %w", err)
	}
	defer rows.Close()

	var list []Account
	for rows.Next() {
		var a Account
		var secret, tags string
		if err := rows.Scan(&a.ID, &a.Name, &a.Account, &a.Issuer, &a.Type, &secret, &tags,
			&a.Counter, &a.Digit, &a.Period, &a.Created); err != nil {
			return nil, fmt.Errorf("core: scan account: %w", err)
		}
		plain, err := DecryptSecret(secret, s.dek)
		if err != nil {
			return nil, fmt.Errorf("core: decrypt account %d: %w", a.ID, err)
		}
		a.Secret = plain
		a.Tags = splitTags(tags)
		list = append(list, a)
	}
	return list, rows.Err()
}

// Add stores a new account and returns its id.
func (s *Store) Add(a Account) (int64, error) {
	if !s.Unlocked() {
		return 0, errors.New("core: vault is locked")
	}
	sealed, err := EncryptSecret(a.Secret, s.dek)
	if err != nil {
		return 0, err
	}
	if a.Created == "" {
		a.Created = time.Now().Format(time.RFC3339)
	}
	res, err := s.db.Exec("INSERT INTO "+tableAccount+
		"(name,account,issuer,type,secret,tags,counter,digit,period,created) values(?,?,?,?,?,?,?,?,?,?)",
		a.Name, a.Account, a.Issuer, string(a.Type), sealed, joinTags(a.Tags),
		a.Counter, a.Digit, a.Period, a.Created)
	if err != nil {
		return 0, fmt.Errorf("core: insert account: %w", err)
	}
	return res.LastInsertId()
}

// Update replaces the mutable fields of an account.
func (s *Store) Update(a Account) error {
	if !s.Unlocked() {
		return errors.New("core: vault is locked")
	}
	var sealed string
	if a.Secret != "" {
		var err error
		sealed, err = EncryptSecret(a.Secret, s.dek)
		if err != nil {
			return err
		}
	}
	_, err := s.db.Exec("update "+tableAccount+" set name=?, account=?, issuer=?, tags=?, "+
		"secret = CASE WHEN ? = '' THEN secret ELSE ? END where id=?",
		a.Name, a.Account, a.Issuer, joinTags(a.Tags), sealed, sealed, a.ID)
	return err
}

// Delete removes an account by id.
func (s *Store) Delete(id int64) error {
	_, err := s.db.Exec("delete from "+tableAccount+" where id=?", id)
	return err
}

// Count returns the number of stored accounts.
func (s *Store) Count() int {
	var n int
	_ = s.db.QueryRow("select count(*) from " + tableAccount).Scan(&n)
	return n
}

// splitTags parses the comma separated tag column.
func splitTags(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

// joinTags renders tags into the comma separated tag column.
func joinTags(tags []string) string {
	clean := make([]string, 0, len(tags))
	for _, t := range tags {
		if t = strings.TrimSpace(t); t != "" {
			clean = append(clean, t)
		}
	}
	return strings.Join(clean, ",")
}

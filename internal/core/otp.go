package core

import (
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/pquerna/otp"
	"github.com/pquerna/otp/totp"
)

// OTPType distinguishes the two kinds of one-time password.
type OTPType string

const (
	// TypeTOTP is a time-based code, the type nearly every service uses.
	TypeTOTP OTPType = "totp"
	// TypeHOTP is a counter-based code.
	TypeHOTP OTPType = "hotp"
)

// Account is one entry of the vault.
type Account struct {
	ID      int64    `json:"id"`
	Name    string   `json:"name"`
	Account string   `json:"account"`
	Issuer  string   `json:"issuer"`
	Type    OTPType  `json:"type"`
	Tags    []string `json:"tags"`
	// Secret is the shared secret. It is excluded from JSON so it can
	// never be serialized into a payload that leaves the core package by
	// accident. Backups use BackupAccount instead.
	Secret string `json:"-"`
	// Counter is the HOTP counter, preserved across export and import.
	Counter uint64 `json:"counter,omitempty"`
	// Digit and Period override the defaults when a service requires them.
	Digit   int    `json:"digit,omitempty"`
	Period  int    `json:"period,omitempty"`
	Created string `json:"created"`
}

// BackupAccount is the serialized form of an account, used by the encrypted
// backup file. Unlike Account it carries the secret, which is why it is a
// separate type.
type BackupAccount struct {
	ID      int64    `json:"id"`
	Name    string   `json:"name"`
	Account string   `json:"account"`
	Issuer  string   `json:"issuer"`
	Type    OTPType  `json:"type"`
	Tags    []string `json:"tags"`
	Secret  string   `json:"secret"`
	Counter uint64   `json:"counter,omitempty"`
	Digit   int      `json:"digit,omitempty"`
	Period  int      `json:"period,omitempty"`
	Created string   `json:"created"`
}

// ToBackup converts an account into its serializable form.
func (a Account) ToBackup() BackupAccount {
	return BackupAccount{
		ID:      a.ID,
		Name:    a.Name,
		Account: a.Account,
		Issuer:  a.Issuer,
		Type:    a.Type,
		Tags:    a.Tags,
		Secret:  a.Secret,
		Counter: a.Counter,
		Digit:   a.Digit,
		Period:  a.Period,
		Created: a.Created,
	}
}

// FromBackup converts a backup entry back into an account.
func (b BackupAccount) FromBackup() Account {
	return Account{
		ID:      b.ID,
		Name:    b.Name,
		Account: b.Account,
		Issuer:  b.Issuer,
		Type:    b.Type,
		Tags:    b.Tags,
		Secret:  b.Secret,
		Counter: b.Counter,
		Digit:   b.Digit,
		Period:  b.Period,
		Created: b.Created,
	}
}

// ParsedEntry is the result of parsing an otpauth:// URI, before it is
// bound to an account id.
type ParsedEntry struct {
	Name    string
	Account string
	Issuer  string
	Type    OTPType
	Secret  string
	Counter uint64
	Digit   int
	Period  int
}

// ErrNotAnOTPAuthURI is returned when a string is not a usable otpauth URI.
var ErrNotAnOTPAuthURI = errors.New("core: not an otpauth:// URI")

// ParseOTPAuthURI parses an otpauth:// URI into its parts.
//
// It accepts the shapes produced by Google Authenticator, Authy, 1Password
// and most other clients, including the optional issuer prefix in the label
// ("GitHub:alice@example.com") and the "secret=" query parameter.
func ParseOTPAuthURI(raw string) (ParsedEntry, error) {
	raw = strings.TrimSpace(raw)
	if !strings.HasPrefix(strings.ToLower(raw), "otpauth://") {
		return ParsedEntry{}, ErrNotAnOTPAuthURI
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ParsedEntry{}, fmt.Errorf("core: parse uri: %w", err)
	}

	entry := ParsedEntry{
		Type:    TypeTOTP,
		Counter: 0,
		Digit:   6,
		Period:  30,
	}

	host := strings.ToLower(u.Host)
	switch host {
	case "totp":
		entry.Type = TypeTOTP
	case "hotp":
		entry.Type = TypeHOTP
	default:
		return ParsedEntry{}, fmt.Errorf("%w: unknown type %q", ErrNotAnOTPAuthURI, host)
	}

	q := u.Query()
	if s := strings.TrimSpace(q.Get("secret")); s != "" {
		entry.Secret = s
	} else {
		return ParsedEntry{}, fmt.Errorf("%w: missing secret", ErrNotAnOTPAuthURI)
	}

	if s := strings.TrimSpace(q.Get("issuer")); s != "" {
		entry.Issuer = s
	}
	if s := strings.TrimSpace(q.Get("counter")); s != "" {
		c, err := strconv.ParseUint(s, 10, 64)
		if err != nil {
			return ParsedEntry{}, fmt.Errorf("%w: bad counter %q", ErrNotAnOTPAuthURI, s)
		}
		entry.Counter = c
	}
	if s := strings.TrimSpace(q.Get("digits")); s != "" {
		d, err := strconv.Atoi(s)
		if err != nil || d < 6 || d > 8 {
			return ParsedEntry{}, fmt.Errorf("%w: bad digits %q", ErrNotAnOTPAuthURI, s)
		}
		entry.Digit = d
	}
	if s := strings.TrimSpace(q.Get("period")); s != "" {
		p, err := strconv.Atoi(s)
		if err != nil || p <= 0 {
			return ParsedEntry{}, fmt.Errorf("%w: bad period %q", ErrNotAnOTPAuthURI, s)
		}
		entry.Period = p
	}

	// The label holds "Issuer:account" in most clients.
	label := strings.TrimPrefix(u.Path, "/")
	label = strings.TrimSpace(label)
	if label != "" {
		issuer, account, found := strings.Cut(label, ":")
		if found {
			issuer = strings.TrimSpace(issuer)
			account = strings.TrimSpace(account)
			if entry.Issuer == "" {
				entry.Issuer = issuer
			}
		} else {
			account = label
		}
		entry.Account = account
	}
	if entry.Account == "" {
		entry.Account = entry.Issuer
	}
	if entry.Name == "" {
		entry.Name = entry.Issuer
		if entry.Name == "" {
			entry.Name = entry.Account
		}
	}

	return entry, nil
}

// ParseOTPAuthURIs parses a batch of URIs, skipping blank lines. It stops at
// the first invalid entry and reports how many were read.
func ParseOTPAuthURIs(raw string) ([]ParsedEntry, int, error) {
	var list []ParsedEntry
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		entry, err := ParseOTPAuthURI(line)
		if err != nil {
			return list, len(list), err
		}
		list = append(list, entry)
	}
	return list, len(list), nil
}

// Code computes the current one-time password of an account and the number
// of seconds until it expires.
func (a Account) Code(now time.Time) (code string, remain int, err error) {
	if a.Type == TypeHOTP {
		return "", 0, errors.New("core: HOTP accounts are not supported for display")
	}
	period := a.Period
	if period <= 0 {
		period = 30
	}
	key, err := otp.NewKeyFromURL(buildURI(a))
	if err != nil {
		return "", 0, fmt.Errorf("core: build otp key: %w", err)
	}
	code, err = totp.GenerateCodeCustom(key.Secret(), now, totp.ValidateOpts{
		Period:    uint(period),
		Skew:      0,
		Digits:    otp.Digits(a.digitsOrDefault()),
		Algorithm: otp.AlgorithmSHA1,
	})
	if err != nil {
		return "", 0, fmt.Errorf("core: generate code: %w", err)
	}
	remain = period - int(now.Unix()%int64(period))
	return code, remain, nil
}

func (a Account) digitsOrDefault() int {
	if a.Digit >= 6 && a.Digit <= 8 {
		return a.Digit
	}
	return 6
}

// buildURI renders an account back into an otpauth:// URI, which is the
// format the standard libraries consume.
func buildURI(a Account) string {
	label := a.Account
	if a.Issuer != "" {
		label = a.Issuer + ":" + a.Account
	}
	u := url.URL{
		Scheme: "otpauth",
		Host:   string(a.Type),
		Path:   "/" + label,
	}
	q := url.Values{}
	q.Set("secret", a.Secret)
	if a.Issuer != "" {
		q.Set("issuer", a.Issuer)
	}
	if a.Digit > 0 {
		q.Set("digits", strconv.Itoa(a.Digit))
	}
	if a.Period > 0 {
		q.Set("period", strconv.Itoa(a.Period))
	}
	if a.Type == TypeHOTP {
		q.Set("counter", strconv.FormatUint(a.Counter, 10))
	}
	u.RawQuery = q.Encode()
	return u.String()
}

// ToOTPAuthURI renders an account as an otpauth:// URI, for export.
func (a Account) ToOTPAuthURI() string {
	return buildURI(a)
}

// ValidateSecret reports whether a secret looks like usable base32.
func ValidateSecret(secret string) error {
	s := strings.ToUpper(strings.TrimSpace(secret))
	if s == "" {
		return errors.New("core: empty secret")
	}
	if _, err := base32Decode(s); err != nil {
		return fmt.Errorf("core: invalid base32 secret: %w", err)
	}
	return nil
}

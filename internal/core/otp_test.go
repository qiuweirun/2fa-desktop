package core

import (
	"strings"
	"testing"
	"time"
)

func TestParseOTPAuthURI(t *testing.T) {
	entry, err := ParseOTPAuthURI("otpauth://totp/GitHub:alice@example.com?secret=JBSWY3DPEHPK3PXP&issuer=GitHub")
	if err != nil {
		t.Fatalf("ParseOTPAuthURI: %v", err)
	}
	if entry.Type != TypeTOTP {
		t.Fatalf("type should be totp, got %q", entry.Type)
	}
	if entry.Issuer != "GitHub" {
		t.Fatalf("issuer should be GitHub, got %q", entry.Issuer)
	}
	if entry.Account != "alice@example.com" {
		t.Fatalf("account should be alice@example.com, got %q", entry.Account)
	}
	if entry.Secret != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("secret should be JBSWY3DPEHPK3PXP, got %q", entry.Secret)
	}
	if entry.Digit != 6 {
		t.Fatalf("digits should default to 6, got %d", entry.Digit)
	}
	if entry.Period != 30 {
		t.Fatalf("period should default to 30, got %d", entry.Period)
	}
}

func TestParseOTPAuthURILabelWithoutIssuer(t *testing.T) {
	entry, err := ParseOTPAuthURI("otpauth://totp/alice?secret=JBSWY3DPEHPK3PXP")
	if err != nil {
		t.Fatalf("ParseOTPAuthURI: %v", err)
	}
	if entry.Account != "alice" {
		t.Fatalf("account should be alice, got %q", entry.Account)
	}
	if entry.Issuer != "" {
		t.Fatalf("issuer should be empty, got %q", entry.Issuer)
	}
}

func TestParseOTPAuthURIHOTP(t *testing.T) {
	entry, err := ParseOTPAuthURI("otpauth://hotp/Acme:alice?secret=JBSWY3DPEHPK3PXP&counter=42")
	if err != nil {
		t.Fatalf("ParseOTPAuthURI: %v", err)
	}
	if entry.Type != TypeHOTP {
		t.Fatalf("type should be hotp, got %q", entry.Type)
	}
	if entry.Counter != 42 {
		t.Fatalf("counter should be 42, got %d", entry.Counter)
	}
}

func TestParseOTPAuthURIDigitsAndPeriod(t *testing.T) {
	entry, err := ParseOTPAuthURI("otpauth://totp/Svc?secret=JBSWY3DPEHPK3PXP&digits=8&period=60")
	if err != nil {
		t.Fatalf("ParseOTPAuthURI: %v", err)
	}
	if entry.Digit != 8 {
		t.Fatalf("digits should be 8, got %d", entry.Digit)
	}
	if entry.Period != 60 {
		t.Fatalf("period should be 60, got %d", entry.Period)
	}
}

func TestParseOTPAuthURIRejectsBadInput(t *testing.T) {
	bad := []string{
		"",
		"https://example.com",
		"otpauth://totp/Name", // no secret
		"otpauth://unknown/Name?secret=JBSWY3DPEHPK3PXP", // unknown type
		"otpauth://totp/Name?secret=JBSWY3DPEHPK3PXP&digits=99",
		"otpauth://totp/Name?secret=JBSWY3DPEHPK3PXP&period=0",
		"otpauth://hotp/Name?secret=JBSWY3DPEHPK3PXP&counter=abc",
	}
	for _, raw := range bad {
		if _, err := ParseOTPAuthURI(raw); err == nil {
			t.Fatalf("%q should be rejected", raw)
		}
	}
}

func TestParseOTPAuthURIsBatch(t *testing.T) {
	raw := strings.Join([]string{
		"otpauth://totp/A?secret=JBSWY3DPEHPK3PXP",
		"",
		"otpauth://totp/B?secret=KRSXG5CTMVRXEZLU",
	}, "\n")

	list, count, err := ParseOTPAuthURIs(raw)
	if err != nil {
		t.Fatalf("ParseOTPAuthURIs: %v", err)
	}
	if count != 2 || len(list) != 2 {
		t.Fatalf("expected 2 entries, got %d", count)
	}
	if list[0].Account != "A" || list[1].Account != "B" {
		t.Fatalf("unexpected accounts: %q %q", list[0].Account, list[1].Account)
	}
}

// TestCodeMatchesRFC6238 checks the generated codes against the official
// test vectors of RFC 6238, using the SHA-1 variant.
func TestCodeMatchesRFC6238(t *testing.T) {
	// RFC 6238 Appendix B uses the ASCII "12345678901234567890" as the
	// shared secret, which is the base32 encoding below.
	const secret = "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"

	cases := []struct {
		unix int64
		want string
	}{
		{59, "94287082"},         // T = 1
		{1111111109, "07081804"}, // T = 0x00000000023523EC
		{1111111111, "14050471"},
		{1234567890, "89005924"},
		{2000000000, "69279037"}, // T = 0x0000000003F940AA
		{20000000000, "65353130"},
	}

	for _, tc := range cases {
		a := Account{
			Type:   TypeTOTP,
			Secret: secret,
			Digit:  8,
			Period: 30,
		}
		code, _, err := a.Code(time.Unix(tc.unix, 0))
		if err != nil {
			t.Fatalf("Code at %d: %v", tc.unix, err)
		}
		if code != tc.want {
			t.Errorf("code at unix %d: got %s want %s", tc.unix, code, tc.want)
		}
	}
}

func TestCodeRemain(t *testing.T) {
	a := Account{Type: TypeTOTP, Secret: "JBSWY3DPEHPK3PXP", Digit: 6, Period: 30}

	// Unix 990 is a multiple of the 30 second period, so a full period is
	// left before the code rolls over.
	_, remain, err := a.Code(time.Unix(990, 0))
	if err != nil {
		t.Fatalf("Code: %v", err)
	}
	if remain != 30 {
		t.Fatalf("remain should be 30 at a boundary, got %d", remain)
	}

	// Ten seconds later twenty seconds are left.
	_, remain, err = a.Code(time.Unix(1000, 0))
	if err != nil {
		t.Fatalf("Code: %v", err)
	}
	if remain != 20 {
		t.Fatalf("remain should be 20 ten seconds in, got %d", remain)
	}

	// One second before the rollover only one second is left.
	_, remain, err = a.Code(time.Unix(1019, 0))
	if err != nil {
		t.Fatalf("Code: %v", err)
	}
	if remain != 1 {
		t.Fatalf("remain should be 1 just before the rollover, got %d", remain)
	}
}

func TestHOTPCodeIsNotSupported(t *testing.T) {
	a := Account{Type: TypeHOTP, Secret: "JBSWY3DPEHPK3PXP"}
	if _, _, err := a.Code(time.Now()); err == nil {
		t.Fatal("HOTP display must report an error")
	}
}

func TestValidateSecret(t *testing.T) {
	if err := ValidateSecret("JBSWY3DPEHPK3PXP"); err != nil {
		t.Fatalf("a valid base32 secret should pass: %v", err)
	}
	if err := ValidateSecret(""); err == nil {
		t.Fatal("an empty secret should fail")
	}
	if err := ValidateSecret("not-base32-!!!"); err == nil {
		t.Fatal("an invalid base32 secret should fail")
	}
}

func TestAccountToOTPAuthURI(t *testing.T) {
	a := Account{
		Type:    TypeTOTP,
		Name:    "GitHub",
		Account: "alice",
		Issuer:  "GitHub",
		Secret:  "JBSWY3DPEHPK3PXP",
		Digit:   6,
		Period:  30,
	}
	uri := a.ToOTPAuthURI()
	entry, err := ParseOTPAuthURI(uri)
	if err != nil {
		t.Fatalf("the rendered URI should parse again: %v (%s)", err, uri)
	}
	if entry.Secret != a.Secret || entry.Issuer != a.Issuer || entry.Account != a.Account {
		t.Fatalf("round trip mismatch: %+v", entry)
	}
}

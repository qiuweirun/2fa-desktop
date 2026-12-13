package core

import "encoding/base32"

// base32Decode decodes the unpadded base32 alphabet used by TOTP secrets.
func base32Decode(s string) ([]byte, error) {
	return base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(s)
}

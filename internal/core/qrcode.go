package core

import (
	"errors"
	"fmt"
	"image"
	"strings"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

// ErrNoQRCode is returned when an image contains no readable QR code.
var ErrNoQRCode = errors.New("core: no QR code found in the image")

// DecodeQRCode extracts the text of the first QR code found in an image.
func DecodeQRCode(img image.Image) (string, error) {
	if img == nil {
		return "", errors.New("core: nil image")
	}
	bmp, err := gozxing.NewBinaryBitmapFromImage(img)
	if err != nil {
		return "", fmt.Errorf("core: prepare image: %w", err)
	}
	reader := qrcode.NewQRCodeReader()
	result, err := reader.Decode(bmp, nil)
	if err != nil {
		return "", fmt.Errorf("%w: %s", ErrNoQRCode, err)
	}
	return strings.TrimSpace(result.GetText()), nil
}

// DecodeOTPAuthFromImage decodes an image and parses the QR code it holds as
// an otpauth:// URI.
func DecodeOTPAuthFromImage(img image.Image) (ParsedEntry, error) {
	text, err := DecodeQRCode(img)
	if err != nil {
		return ParsedEntry{}, err
	}
	return ParseOTPAuthURI(text)
}

package core

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"

	"github.com/makiuchi-d/gozxing"
	"github.com/makiuchi-d/gozxing/qrcode"
)

// writeQRCode renders the given text as a QR code and returns it as an
// image, so the decoder can be tested against a real picture.
func writeQRCode(t *testing.T, text string) image.Image {
	t.Helper()
	writer := qrcode.NewQRCodeWriter()
	matrix, err := writer.Encode(text, gozxing.BarcodeFormat_QR_CODE, 256, 256, nil)
	if err != nil {
		t.Fatalf("encode QR code: %v", err)
	}
	width, height := matrix.GetWidth(), matrix.GetHeight()
	img := image.NewGray(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			if matrix.Get(x, y) {
				img.SetGray(x, y, color.Gray{Y: 0})
			} else {
				img.SetGray(x, y, color.Gray{Y: 255})
			}
		}
	}
	return img
}

func TestDecodeQRCode(t *testing.T) {
	const uri = "otpauth://totp/GitHub:alice@example.com?secret=JBSWY3DPEHPK3PXP&issuer=GitHub"
	img := writeQRCode(t, uri)

	got, err := DecodeQRCode(img)
	if err != nil {
		t.Fatalf("DecodeQRCode: %v", err)
	}
	if got != uri {
		t.Fatalf("decoded text mismatch:\n got %q\nwant %q", got, uri)
	}
}

func TestDecodeOTPAuthFromImage(t *testing.T) {
	const uri = "otpauth://totp/AWS:ops?secret=KRSXG5CTMVRXEZLU&issuer=AWS"
	img := writeQRCode(t, uri)

	entry, err := DecodeOTPAuthFromImage(img)
	if err != nil {
		t.Fatalf("DecodeOTPAuthFromImage: %v", err)
	}
	if entry.Issuer != "AWS" {
		t.Fatalf("issuer should be AWS, got %q", entry.Issuer)
	}
	if entry.Account != "ops" {
		t.Fatalf("account should be ops, got %q", entry.Account)
	}
	if entry.Secret != "KRSXG5CTMVRXEZLU" {
		t.Fatalf("secret should be KRSXG5CTMVRXEZLU, got %q", entry.Secret)
	}
}

func TestDecodeQRCodeWithoutCode(t *testing.T) {
	// A plain white image holds no QR code.
	img := image.NewGray(image.Rect(0, 0, 64, 64))
	for y := range 64 {
		for x := range 64 {
			img.SetGray(x, y, color.Gray{Y: 255})
		}
	}
	if _, err := DecodeQRCode(img); err == nil {
		t.Fatal("an image without a QR code must report an error")
	}
}

func TestDecodeQRCodeNilImage(t *testing.T) {
	if _, err := DecodeQRCode(nil); err == nil {
		t.Fatal("a nil image must report an error")
	}
}

// TestPNGEncoding keeps the helper honest: the image used by the decoder
// has to be a valid PNG.
func TestPNGEncoding(t *testing.T) {
	img := writeQRCode(t, "hello")
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode PNG: %v", err)
	}
	if buf.Len() == 0 {
		t.Fatal("the PNG should not be empty")
	}
}

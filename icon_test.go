package main

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

// TestTrayDarkIconKeepsTheShape checks that the icon for the dark theme
// shows the same shape as the original: the notification area is dark in
// that theme, so the icon has to be light, but it still has to be the
// same lock.
func TestTrayDarkIconKeepsTheShape(t *testing.T) {
	light := decodePNG(t, trayIconPNG)
	dark := decodePNG(t, trayDarkIcon())

	if light.Bounds() != dark.Bounds() {
		t.Fatalf("size %v, want %v", dark.Bounds(), light.Bounds())
	}

	bounds := light.Bounds()
	for y := bounds.Min.Y; y < bounds.Max.Y; y++ {
		for x := bounds.Min.X; x < bounds.Max.X; x++ {
			_, _, _, lightAlpha := light.At(x, y).RGBA()
			_, _, _, darkAlpha := dark.At(x, y).RGBA()
			if (lightAlpha > 0) != (darkAlpha > 0) {
				t.Fatalf("the shape differs at %d,%d", x, y)
			}

			// Every visible pixel has to be light, or it disappears on
			// the dark notification area. The colour is read without
			// the transparency folded into it, because a half
			// transparent edge is dark in the raw values and still
			// light on the screen.
			if darkAlpha > 0 {
				nrgba := color.NRGBAModel.Convert(dark.At(x, y)).(color.NRGBA)
				if nrgba.R < 0xc0 || nrgba.G < 0xc0 || nrgba.B < 0xc0 {
					t.Fatalf("the pixel at %d,%d is too dark: #%02x%02x%02x",
						x, y, nrgba.R, nrgba.G, nrgba.B)
				}
			}
		}
	}
}

// TestAppIconIsNotEmpty checks that the application icon is a real image,
// because a broken one leaves the task bar with a blank placeholder.
func TestAppIconIsNotEmpty(t *testing.T) {
	img := decodePNG(t, appIconPNG)
	bounds := img.Bounds()
	if bounds.Dx() < 32 || bounds.Dy() < 32 {
		t.Fatalf("size %v, want at least 32x32", bounds)
	}
}

func decodePNG(t *testing.T, data []byte) image.Image {
	t.Helper()
	if len(data) == 0 {
		t.Fatal("the image is empty")
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("decode the image: %v", err)
	}
	return img
}

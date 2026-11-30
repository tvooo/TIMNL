package render

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestPanelPNG(t *testing.T) {
	img := image.NewRGBA(image.Rect(0, 0, 7, 2))
	// Neutral greys round to the nearest perceived level: 0, 45, 170, 255
	greys := []uint8{0, 22, 23, 107, 108, 212, 213}
	want := []uint8{0, 0, 85, 85, 170, 170, 255}
	for x, g := range greys {
		img.Set(x, 0, color.RGBA{g, g, g, 255})
		img.Set(x, 1, color.RGBA{193, 0, 7, 255}) // red-700 is dark grey on the panel
	}
	raw, err := PanelPNG(img)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	if cfg.ColorModel != color.GrayModel {
		t.Errorf("colour model %v, want greyscale", cfg.ColorModel)
	}
	out, err := png.Decode(bytes.NewReader(raw))
	if err != nil {
		t.Fatal(err)
	}
	for x := range greys {
		if got := color.GrayModel.Convert(out.At(x, 0)).(color.Gray).Y; got != want[x] {
			t.Errorf("grey %d → %d, want %d", greys[x], got, want[x])
		}
		if got := color.GrayModel.Convert(out.At(x, 1)).(color.Gray).Y; got != 85 {
			t.Errorf("red → %d, want 85", got)
		}
	}
}

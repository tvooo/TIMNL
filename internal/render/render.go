// Package render turns pages into images for the panel.
package render

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"image"
	"image/png"
	"math"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/tvooo/timnl/internal/views"
)

// Chromium screenshots pages served at BaseURL.
type Chromium struct {
	Path    string
	BaseURL string
}

// Screenshot captures the page at path (e.g. "/preview/week") at the
// panel's size. Each call runs its own short-lived browser.
func (c Chromium) Screenshot(ctx context.Context, path string) (image.Image, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	dir, err := os.MkdirTemp("", "timnl-chromium-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)

	var stderr bytes.Buffer
	cmd := exec.CommandContext(ctx, c.Path,
		"--headless",
		"--disable-gpu",
		"--hide-scrollbars",
		"--no-first-run",
		"--use-mock-keychain",
		"--user-data-dir="+dir,
		"about:blank",
	)
	cmd.Stderr = &stderr
	browser, err := startCDP(cmd)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", c.Path, err)
	}
	defer cmd.Wait()
	defer cmd.Process.Kill()

	shot, err := capture(ctx, browser, c.BaseURL+path)
	if err != nil {
		return nil, fmt.Errorf("%w\n%s", err, lastLines(stderr.String(), 5))
	}
	browser.call(ctx, "", "Browser.close", nil, nil)

	img, err := png.Decode(bytes.NewReader(shot))
	if err != nil {
		return nil, err
	}
	if b := img.Bounds(); b.Dx() != views.Width || b.Dy() != views.Height {
		return nil, fmt.Errorf("screenshot is %dx%d, want %dx%d", b.Dx(), b.Dy(), views.Width, views.Height)
	}
	return img, nil
}

func capture(ctx context.Context, b *cdp, url string) ([]byte, error) {
	var target struct{ TargetID string }
	if err := b.call(ctx, "", "Target.createTarget", map[string]any{"url": "about:blank"}, &target); err != nil {
		return nil, err
	}
	var attached struct{ SessionID string }
	if err := b.call(ctx, "", "Target.attachToTarget", map[string]any{"targetId": target.TargetID, "flatten": true}, &attached); err != nil {
		return nil, err
	}
	s := attached.SessionID
	if err := b.call(ctx, s, "Emulation.setDeviceMetricsOverride", map[string]any{
		"width": views.Width, "height": views.Height, "deviceScaleFactor": 1, "mobile": false,
	}, nil); err != nil {
		return nil, err
	}
	if err := b.call(ctx, s, "Page.enable", nil, nil); err != nil {
		return nil, err
	}
	var nav struct{ ErrorText string }
	if err := b.call(ctx, s, "Page.navigate", map[string]any{"url": url}, &nav); err != nil {
		return nil, err
	}
	if nav.ErrorText != "" {
		return nil, fmt.Errorf("loading %s: %s", url, nav.ErrorText)
	}
	if err := b.wait(ctx, s, "Page.loadEventFired"); err != nil {
		return nil, err
	}
	if err := b.call(ctx, s, "Runtime.evaluate", map[string]any{
		"expression": "document.fonts.ready.then(() => true)", "awaitPromise": true,
	}, nil); err != nil {
		return nil, err
	}
	var shot struct{ Data string }
	if err := b.call(ctx, s, "Page.captureScreenshot", map[string]any{"format": "png"}, &shot); err != nil {
		return nil, err
	}
	return base64.StdEncoding.DecodeString(shot.Data)
}

func lastLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	return strings.Join(lines[max(0, len(lines)-n):], "\n")
}

// How light each of the panel's 4 grey levels looks (0–255); dark grey is
// nearly black. Pixels round to the nearest.
var perceivedLevels = [4]float64{0, 45, 170, 255}

// PanelPNG converts img to the panel's 2-bit greyscale.
func PanelPNG(img image.Image) ([]byte, error) {
	b := img.Bounds()
	levels := make([]byte, b.Dx()*b.Dy())
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			levels[(y-b.Min.Y)*b.Dx()+(x-b.Min.X)] = nearestLevel[luminance(r, g, bl)]
		}
	}
	return encodeGray2(levels, b.Dx(), b.Dy())
}

var (
	// sRGB 8-bit to linear light
	toLinear [256]float64
	// 8-bit grey to the index of the nearest perceived level
	nearestLevel [256]byte
)

func init() {
	for i := range 256 {
		v := float64(i) / 255
		if v <= 0.04045 {
			toLinear[i] = v / 12.92
		} else {
			toLinear[i] = math.Pow((v+0.055)/1.055, 2.4)
		}
		best := 0
		for l, t := range perceivedLevels {
			if math.Abs(float64(i)-t) < math.Abs(float64(i)-perceivedLevels[best]) {
				best = l
			}
		}
		nearestLevel[i] = byte(best)
	}
}

// luminance is the grey a colour turns into, computed in linear light and
// encoded back to sRGB, as libvips does.
func luminance(r, g, b uint32) byte {
	y := 0.2126*toLinear[r>>8] + 0.7152*toLinear[g>>8] + 0.0722*toLinear[b>>8]
	if y <= 0.0031308 {
		y *= 12.92
	} else {
		y = 1.055*math.Pow(y, 1/2.4) - 0.055
	}
	return byte(math.Round(math.Min(1, math.Max(0, y)) * 255))
}

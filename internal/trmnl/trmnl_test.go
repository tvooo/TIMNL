package trmnl

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBatteryPercent(t *testing.T) {
	for v, want := range map[float64]int{4.3: 100, 4.2: 100, 3.95: 73, 3.8: 50, 3.45: 3, 3.3: 0} {
		if got := batteryPercent(v); got != want {
			t.Errorf("batteryPercent(%v) = %d, want %d", v, got, want)
		}
	}
}

func newServer(t *testing.T, stateDir string) *http.ServeMux {
	t.Helper()
	s := &Server{
		Pages:       []string{"agenda", "week", "energy"},
		RefreshRate: 15 * time.Minute,
		WipeHour:    3,
		Location:    time.UTC,
		StateDir:    stateDir,
		Render:      func(context.Context, string) ([]byte, error) { return []byte("png"), nil },
	}
	mux := http.NewServeMux()
	s.Register(mux)
	return mux
}

// display returns the page a display call shows, or "wipe".
func display(t *testing.T, mux *http.ServeMux) string {
	t.Helper()
	req := httptest.NewRequest("GET", "/api/display", nil)
	req.Header.Set("ID", "AA:BB")
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, req)
	var res struct{ Filename string }
	if err := json.NewDecoder(rec.Body).Decode(&res); err != nil {
		t.Fatalf("%d %s", rec.Code, err)
	}
	if strings.HasPrefix(res.Filename, "screen_wiper-") {
		return "wipe"
	}
	return strings.Split(res.Filename, "-")[0]
}

func TestRotation(t *testing.T) {
	dir := t.TempDir()
	mux := newServer(t, dir)
	for _, want := range []string{"agenda", "week"} {
		if got := display(t, mux); got != want {
			t.Fatalf("got %s, want %s", got, want)
		}
	}

	// A restart continues the rotation, without a wipe
	mux = newServer(t, dir)
	for _, want := range []string{"energy", "agenda"} {
		if got := display(t, mux); got != want {
			t.Fatalf("after restart: got %s, want %s", got, want)
		}
	}

	// The first request after the wipe hour wipes, then the rotation goes on
	path := filepath.Join(dir, "devices.json")
	raw, _ := os.ReadFile(path)
	var devices map[string]device
	json.Unmarshal(raw, &devices)
	d := devices["AA:BB"]
	d.LastWipe = d.LastWipe.Add(-25 * time.Hour)
	devices["AA:BB"] = d
	raw, _ = json.Marshal(devices)
	os.WriteFile(path, raw, 0o644)
	mux = newServer(t, dir)
	for _, want := range []string{"wipe", "week", "energy"} {
		if got := display(t, mux); got != want {
			t.Fatalf("after a day: got %s, want %s", got, want)
		}
	}
}

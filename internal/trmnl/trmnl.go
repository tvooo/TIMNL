// Package trmnl serves pages to devices running TRMNL firmware ("bring your
// own server"). Each /api/display call advances to the next page, so the
// device's button flips pages too. No device authentication: it's LAN-only.
package trmnl

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type Battery struct {
	Voltage    float64   `json:"voltage"`
	Percent    int       `json:"percent"`
	ReportedAt time.Time `json:"reportedAt"`
}

type Server struct {
	Pages       []string
	RefreshRate time.Duration
	// Each device gets an anti-ghosting wipe on its first request after a
	// server start and on its first request after this hour each day.
	WipeHour int
	Location *time.Location
	StateDir string
	// Render returns the named page as a PNG for the panel.
	Render func(ctx context.Context, page string) ([]byte, error)

	mu        sync.Mutex
	pageIndex map[string]int
	lastWipe  map[string]time.Time
	images    map[string][]byte
	imageLog  []string
	battery   *Battery
}

// The firmware fetches the image after the display call, so recent images
// are kept until then.
const keptImages = 16

func (s *Server) Register(mux *http.ServeMux) {
	s.pageIndex = map[string]int{}
	s.lastWipe = map[string]time.Time{}
	s.images = map[string][]byte{}
	s.loadBattery()

	mux.HandleFunc("GET /api/setup", s.setup)
	mux.HandleFunc("GET /api/display", s.display)
	mux.HandleFunc("POST /api/log", func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(io.LimitReader(r.Body, 64<<10))
		log.Printf("[log] %s: %s", r.Header.Get("ID"), body)
		w.WriteHeader(http.StatusNoContent)
	})
	mux.HandleFunc("GET /images/{name}", s.image)
}

// BatteryPercent is the last reported battery level, nil if none yet.
func (s *Server) BatteryPercent() *int {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.battery == nil {
		return nil
	}
	p := s.battery.Percent
	return &p
}

func (s *Server) setup(w http.ResponseWriter, r *http.Request) {
	id := r.Header.Get("ID")
	log.Printf("[setup] %s (%s, fw %s)", id, r.Header.Get("Model"), r.Header.Get("FW-Version"))
	sum := sha256.Sum256([]byte(id))
	friendly := strings.ToUpper(strings.ReplaceAll(id, ":", ""))
	friendly = friendly[max(0, len(friendly)-6):]
	res := map[string]any{
		"status":      200,
		"api_key":     hex.EncodeToString(sum[:])[:22],
		"friendly_id": friendly,
		"message":     "Welcome to the kitchen dashboard",
	}
	if len(s.Pages) > 0 {
		if url, name, err := s.screen(r, s.Pages[0]); err == nil {
			res["image_url"], res["filename"] = url, name
		} else {
			log.Printf("[setup] %s: %v", id, err)
		}
	}
	writeJSON(w, res)
}

func (s *Server) display(w http.ResponseWriter, r *http.Request) {
	id := r.Header.Get("ID")
	if len(s.Pages) == 0 {
		http.Error(w, "no pages configured", http.StatusServiceUnavailable)
		return
	}
	s.saveBattery(r.Header.Get("Battery-Voltage"))

	// A "screen_wiper" filename makes the firmware flash the panel black
	// and white for 2–3 minutes, then request the next screen right away.
	// The panel shows our pages in 4-grey mode, whose refresh doesn't fully
	// clear the previous image, so ghosting builds up over the day.
	if s.wipeDue(id) {
		url, _, err := s.latestScreen(r)
		if err != nil {
			s.fail(w, id, err)
			return
		}
		log.Printf("[display] %s → screen wipe", id)
		writeJSON(w, map[string]any{
			"status":       0,
			"image_url":    url,
			"filename":     fmt.Sprintf("screen_wiper-%d", time.Now().Unix()),
			"refresh_rate": int(s.RefreshRate.Seconds()),
		})
		return
	}

	s.mu.Lock()
	index, ok := s.pageIndex[id]
	if ok {
		index = (index + 1) % len(s.Pages)
	}
	s.pageIndex[id] = index
	s.mu.Unlock()
	page := s.Pages[index]

	url, name, err := s.screen(r, page)
	if err != nil {
		s.fail(w, id, err)
		return
	}
	log.Printf("[display] %s → %s (battery %s V, rssi %s)", id, page, r.Header.Get("Battery-Voltage"), r.Header.Get("RSSI"))
	writeJSON(w, map[string]any{
		"status":           0,
		"image_url":        url,
		"filename":         name,
		"refresh_rate":     int(s.RefreshRate.Seconds()),
		"reset_firmware":   false,
		"update_firmware":  false,
		"firmware_url":     nil,
		"special_function": "none",
	})
}

func (s *Server) fail(w http.ResponseWriter, id string, err error) {
	log.Printf("[display] %s: %v", id, err)
	http.Error(w, "rendering failed", http.StatusServiceUnavailable)
}

func (s *Server) wipeDue(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now().In(s.Location)
	boundary := time.Date(now.Year(), now.Month(), now.Day(), s.WipeHour, 0, 0, 0, s.Location)
	if now.Before(boundary) {
		boundary = boundary.AddDate(0, 0, -1)
	}
	last, ok := s.lastWipe[id]
	if ok && !last.Before(boundary) {
		return false
	}
	s.lastWipe[id] = now
	return true
}

// screen renders page and returns its URL and filename. The firmware only
// downloads an image when its filename changes, so the render time goes
// into the name. Max 31 characters.
func (s *Server) screen(r *http.Request, page string) (url, name string, err error) {
	png, err := s.Render(r.Context(), page)
	if err != nil {
		return "", "", fmt.Errorf("%s: %w", page, err)
	}
	name = fmt.Sprintf("%s-%d", page, time.Now().Unix())
	if len(name) > 31 {
		return "", "", fmt.Errorf("filename %q longer than 31 characters", name)
	}
	s.mu.Lock()
	if _, exists := s.images[name]; !exists {
		s.imageLog = append(s.imageLog, name)
	}
	s.images[name] = png
	for len(s.imageLog) > keptImages {
		delete(s.images, s.imageLog[0])
		s.imageLog = s.imageLog[1:]
	}
	s.mu.Unlock()
	return imageURL(r, name), name, nil
}

// latestScreen is the most recent image, rendering the first page if none.
func (s *Server) latestScreen(r *http.Request) (url, name string, err error) {
	s.mu.Lock()
	if n := len(s.imageLog); n > 0 {
		name = s.imageLog[n-1]
	}
	s.mu.Unlock()
	if name != "" {
		return imageURL(r, name), name, nil
	}
	return s.screen(r, s.Pages[0])
}

func imageURL(r *http.Request, name string) string {
	return "http://" + r.Host + "/images/" + name + ".png"
}

func (s *Server) image(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSuffix(r.PathValue("name"), ".png")
	s.mu.Lock()
	png, ok := s.images[name]
	s.mu.Unlock()
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Content-Length", strconv.Itoa(len(png)))
	w.Write(png)
}

// Single-cell LiPo, volts to percent; interpolated in between
var dischargeCurve = [][2]float64{
	{4.2, 100}, {4.1, 90}, {4.0, 80}, {3.9, 65}, {3.8, 50},
	{3.7, 30}, {3.6, 15}, {3.5, 5}, {3.4, 0},
}

func batteryPercent(volts float64) int {
	if volts >= dischargeCurve[0][0] {
		return 100
	}
	for i := 1; i < len(dischargeCurve); i++ {
		v, p := dischargeCurve[i][0], dischargeCurve[i][1]
		if volts >= v {
			vAbove, pAbove := dischargeCurve[i-1][0], dischargeCurve[i-1][1]
			return int(p + (volts-v)/(vAbove-v)*(pAbove-p) + 0.5)
		}
	}
	return 0
}

func (s *Server) batteryPath() string { return filepath.Join(s.StateDir, "battery.json") }

func (s *Server) saveBattery(header string) {
	volts, err := strconv.ParseFloat(header, 64)
	if err != nil || volts <= 0 {
		return
	}
	b := &Battery{volts, batteryPercent(volts), time.Now()}
	s.mu.Lock()
	s.battery = b
	s.mu.Unlock()
	raw, _ := json.MarshalIndent(b, "", "  ")
	if err := os.MkdirAll(s.StateDir, 0o755); err == nil {
		err = os.WriteFile(s.batteryPath(), raw, 0o644)
	}
	if err != nil {
		log.Printf("[battery] saving: %v", err)
	}
}

func (s *Server) loadBattery() {
	raw, err := os.ReadFile(s.batteryPath())
	if errors.Is(err, os.ErrNotExist) {
		return
	}
	var b Battery
	if err == nil {
		err = json.Unmarshal(raw, &b)
	}
	if err != nil {
		log.Printf("[battery] ignoring saved state: %v", err)
		return
	}
	s.battery = &b
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v)
}

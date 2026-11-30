package views

import (
	"context"
	"embed"
	"fmt"
	"io"

	"github.com/a-h/templ"
)

// Lucide icons (ISC licence), as the inner markup of their SVGs.
//
//go:embed icons/*.svg
var iconFS embed.FS

func icon(name string, size int) templ.Component {
	body, err := iconFS.ReadFile("icons/" + name + ".svg")
	if err != nil {
		panic(err)
	}
	return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		_, err := fmt.Fprintf(w, `<svg xmlns="http://www.w3.org/2000/svg" width="%d" height="%d" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">%s</svg>`, size, size, body)
		return err
	})
}

func batteryIcon(percent int) string {
	switch {
	case percent >= 75:
		return "battery-full"
	case percent >= 40:
		return "battery-medium"
	case percent >= 15:
		return "battery-low"
	default:
		return "battery-warning"
	}
}

// WMO weather codes
var weatherCodes = map[int]struct{ icon, description string }{
	0:  {"sun", "Clear sky"},
	1:  {"sun-dim", "Mainly clear"},
	2:  {"cloud-sun", "Partly cloudy"},
	3:  {"cloud", "Overcast"},
	45: {"cloud-fog", "Foggy"},
	48: {"cloud-fog", "Depositing rime fog"},
	51: {"cloud-drizzle", "Light drizzle"},
	53: {"cloud-drizzle", "Moderate drizzle"},
	55: {"cloud-drizzle", "Dense drizzle"},
	61: {"cloud-rain", "Slight rain"},
	63: {"cloud-rain", "Moderate rain"},
	65: {"cloud-rain-wind", "Heavy rain"},
	71: {"cloud-snow", "Slight snow"},
	73: {"cloud-snow", "Moderate snow"},
	75: {"snowflake", "Heavy snow"},
	77: {"snowflake", "Snow grains"},
	80: {"cloud-sun-rain", "Slight rain showers"},
	81: {"cloud-rain", "Moderate rain showers"},
	82: {"cloud-rain-wind", "Violent rain showers"},
	85: {"cloud-snow", "Slight snow showers"},
	86: {"cloud-snow", "Heavy snow showers"},
	95: {"cloud-lightning", "Thunderstorm"},
	96: {"cloud-hail", "Thunderstorm with slight hail"},
	99: {"cloud-hail", "Thunderstorm with heavy hail"},
}

func weatherIcon(code int, size int) templ.Component {
	if w, ok := weatherCodes[code]; ok {
		return icon(w.icon, size)
	}
	return icon("cloud", size)
}

func weatherDescription(code int) string {
	if w, ok := weatherCodes[code]; ok {
		return w.description
	}
	return "Unknown"
}

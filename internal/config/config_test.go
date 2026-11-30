package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func write(t *testing.T, content string) string {
	path := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestLoad(t *testing.T) {
	// YAML and shell syntax in a value must come through literally
	nasty := `*p@ss #word: "it's" \n ${HOME} 123 `
	t.Setenv("TIMNL_TEST_PASSWORD", nasty)
	t.Setenv("TIMNL_TEST_HOST", "example.com")
	c, err := Load(write(t, `
calendar:
  url: https://${TIMNL_TEST_HOST}/dav/
  username: me
  password: ${TIMNL_TEST_PASSWORD}
trmnl:
  wipe_hour: 0
`))
	if err != nil {
		t.Fatal(err)
	}
	if c.Calendar.Password != nasty {
		t.Errorf("password = %q, want %q", c.Calendar.Password, nasty)
	}
	if c.Calendar.URL != "https://example.com/dav/" {
		t.Errorf("url = %q", c.Calendar.URL)
	}
	if c.Calendar.Interval != 15*time.Minute || c.TRMNL.RefreshRate != 15*time.Minute {
		t.Errorf("defaults not applied: %v, %v", c.Calendar.Interval, c.TRMNL.RefreshRate)
	}
	if c.TRMNL.WipeHour != 0 {
		t.Errorf("wipe_hour = %d, want 0", c.TRMNL.WipeHour)
	}
	if c.Tasks != nil {
		t.Error("tasks configured without a section")
	}
}

func TestLoadErrors(t *testing.T) {
	t.Setenv("TIMNL_TEST_HOST", "52.1")
	for content, want := range map[string]string{
		"calendar:\n  password: ${TIMNL_TEST_UNSET}": "TIMNL_TEST_UNSET",
		"calender: {}":                       "calender",
		"home_assistant: {url: x, token: y}": "no meters",
		"timezone: Mars/Olympus_Mons":        "timezone",
		// Expanded values are strings
		"weather:\n  latitude: ${TIMNL_TEST_HOST}": "into float64",
	} {
		if _, err := Load(write(t, content)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: error %v, want it to mention %q", content, err, want)
		}
	}
}

func TestLoadEmpty(t *testing.T) {
	c, err := Load(write(t, ""))
	if err != nil {
		t.Fatal(err)
	}
	if c.Listen != ":8092" {
		t.Errorf("listen = %q", c.Listen)
	}
}

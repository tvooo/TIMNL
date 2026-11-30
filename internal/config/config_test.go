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
	t.Setenv("TIMNL_TEST_PASSWORD", "pa$$word")
	c, err := Load(write(t, `
calendar:
  url: https://example.com/
  username: me
  password: ${TIMNL_TEST_PASSWORD}
trmnl:
  wipe_hour: 0
`))
	if err != nil {
		t.Fatal(err)
	}
	if c.Calendar.Password != "pa$$word" {
		t.Errorf("password = %q", c.Calendar.Password)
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
	for content, want := range map[string]string{
		"calendar: {password: ${TIMNL_TEST_UNSET}}": "TIMNL_TEST_UNSET",
		"calender: {}":                       "calender",
		"home_assistant: {url: x, token: y}": "no meters",
		"timezone: Mars/Olympus_Mons":        "timezone",
	} {
		if _, err := Load(write(t, content)); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: error %v, want it to mention %q", content, err, want)
		}
	}
}

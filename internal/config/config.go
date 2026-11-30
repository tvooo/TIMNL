// Package config loads the YAML config file.
package config

import (
	"bytes"
	"fmt"
	"io"
	"os"
	"regexp"
	"time"

	"go.yaml.in/yaml/v3"
)

type Config struct {
	Listen   string `yaml:"listen"`
	Timezone string `yaml:"timezone"`
	// Fetched data survives restarts here.
	StateDir string `yaml:"state_dir"`
	// Headless browser used to turn pages into images.
	Chromium string `yaml:"chromium"`
	// Pages in the device rotation, in order.
	Pages []string `yaml:"pages"`

	TRMNL struct {
		RefreshRate time.Duration `yaml:"refresh_rate"`
		// Each device gets an anti-ghosting wipe on its first request after
		// this hour.
		WipeHour int `yaml:"wipe_hour"`
	} `yaml:"trmnl"`

	// Sources left out of the file are not fetched.
	Calendar      *Calendar      `yaml:"calendar"`
	Tasks         *Tasks         `yaml:"tasks"`
	HomeAssistant *HomeAssistant `yaml:"home_assistant"`
	Weather       *Weather       `yaml:"weather"`

	Location *time.Location `yaml:"-"`
}

type DAV struct {
	URL      string        `yaml:"url"`
	Username string        `yaml:"username"`
	Password string        `yaml:"password"`
	Interval time.Duration `yaml:"interval"`
}

type Calendar struct {
	DAV `yaml:",inline"`
	// Calendars to combine, by display name. Empty means the first one.
	Calendars []string `yaml:"calendars"`
}

type Tasks struct {
	DAV `yaml:",inline"`
	// Task list by display name. Empty means the first one.
	List string `yaml:"list"`
}

type HomeAssistant struct {
	URL       string        `yaml:"url"`
	Token     string        `yaml:"token"`
	Interval  time.Duration `yaml:"interval"`
	Meters    []Meter       `yaml:"meters"`
	Consumers []Consumer    `yaml:"consumers"`
}

type Meter struct {
	Label string `yaml:"label"`
	// Sensor with today's consumption.
	Usage string `yaml:"usage"`
	// Running cost totals; today's cost is how much they grew since midnight.
	Costs []string `yaml:"costs"`
}

type Consumer struct {
	Name string `yaml:"name"`
	// Running energy total of the device.
	Sensor string `yaml:"sensor"`
}

type Weather struct {
	Latitude  float64       `yaml:"latitude"`
	Longitude float64       `yaml:"longitude"`
	Interval  time.Duration `yaml:"interval"`
}

var envRef = regexp.MustCompile(`\$\{(\w+)\}`)

func expandEnv(n *yaml.Node, missing *[]string) {
	if n.Kind == yaml.ScalarNode && envRef.MatchString(n.Value) {
		n.Value = envRef.ReplaceAllStringFunc(n.Value, func(ref string) string {
			name := envRef.FindStringSubmatch(ref)[1]
			value, ok := os.LookupEnv(name)
			if !ok {
				*missing = append(*missing, name)
			}
			return value
		})
		// Whatever the value looks like, it stays a string
		n.Tag, n.Style = "!!str", yaml.DoubleQuotedStyle
	}
	for _, child := range n.Content {
		expandEnv(child, missing)
	}
}

// Load reads the config file. ${VAR} in string values is replaced with the
// environment variable VAR, after parsing, so any value is safe.
func Load(path string) (*Config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	var missing []string
	expandEnv(&doc, &missing)
	if len(missing) > 0 {
		return nil, fmt.Errorf("%s: environment variables not set: %v", path, missing)
	}
	// Re-encoded to decode strictly; Node.Decode can't reject unknown keys
	if raw, err = yaml.Marshal(&doc); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	c := Config{
		Listen:   ":8092",
		Timezone: "Local",
		StateDir: "state",
		Chromium: "chromium",
		Pages:    []string{"agenda", "week", "energy"},
	}
	c.TRMNL.RefreshRate = 15 * time.Minute
	c.TRMNL.WipeHour = 3
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(&c); err != nil && err != io.EOF {
		return nil, fmt.Errorf("%s: %w", path, err)
	}

	if c.Location, err = time.LoadLocation(c.Timezone); err != nil {
		return nil, fmt.Errorf("timezone: %w", err)
	}
	if c.HomeAssistant != nil && len(c.HomeAssistant.Meters) == 0 {
		return nil, fmt.Errorf("%s: home_assistant: no meters", path)
	}
	var intervals []*time.Duration
	if c.Calendar != nil {
		intervals = append(intervals, &c.Calendar.Interval)
	}
	if c.Tasks != nil {
		intervals = append(intervals, &c.Tasks.Interval)
	}
	if c.HomeAssistant != nil {
		intervals = append(intervals, &c.HomeAssistant.Interval)
	}
	if c.Weather != nil {
		intervals = append(intervals, &c.Weather.Interval)
	}
	for _, d := range intervals {
		if *d == 0 {
			*d = 15 * time.Minute
		}
	}
	return &c, nil
}

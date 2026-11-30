package source

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/tvooo/timnl/internal/config"
)

type Energy struct {
	Meters    []Meter    `json:"meters"`
	Consumers []Consumer `json:"consumers"`
}

type Meter struct {
	Label string `json:"label"`
	// Consumed today.
	Usage float64 `json:"usage"`
	Unit  string  `json:"unit"`
	// Cost of today's usage in euros, nil if unknown.
	Cost        *float64  `json:"cost"`
	LastUpdated time.Time `json:"lastUpdated"`
}

type Consumer struct {
	Name string `json:"name"`
	// Electricity consumed today, in kWh.
	Usage float64 `json:"usage"`
}

var kWhPerUnit = map[string]float64{"Wh": 0.001, "kWh": 1, "MWh": 1000}

func FetchEnergy(c *config.HomeAssistant, loc *time.Location) func(context.Context) (Energy, error) {
	return func(ctx context.Context) (Energy, error) {
		var ids []string
		for _, m := range c.Meters {
			ids = append(ids, m.Costs...)
		}
		for _, d := range c.Consumers {
			ids = append(ids, d.Sensor)
		}
		growth, err := growthToday(ctx, c, ids, loc)
		if err != nil {
			return Energy{}, err
		}

		var e Energy
		for _, m := range c.Meters {
			var state struct {
				State       string    `json:"state"`
				LastUpdated time.Time `json:"last_updated"`
				Attributes  struct {
					Unit string `json:"unit_of_measurement"`
				} `json:"attributes"`
			}
			if err := ha(ctx, c, "states/"+m.Usage, &state); err != nil {
				return Energy{}, err
			}
			usage, err := strconv.ParseFloat(state.State, 64)
			if err != nil {
				return Energy{}, fmt.Errorf("%s: state %q", m.Usage, state.State)
			}
			meter := Meter{Label: m.Label, Usage: usage, Unit: state.Attributes.Unit, LastUpdated: state.LastUpdated}
			cost, known := 0.0, true
			for _, id := range m.Costs {
				g, ok := growth[id]
				known = known && ok
				cost += g.value
			}
			if known {
				meter.Cost = &cost
			}
			e.Meters = append(e.Meters, meter)
		}

		for _, d := range c.Consumers {
			usage := 0.0
			if g, ok := growth[d.Sensor]; ok {
				factor, ok := kWhPerUnit[g.unit]
				if !ok {
					continue
				}
				usage = g.value * factor
			}
			e.Consumers = append(e.Consumers, Consumer{d.Name, usage})
		}
		return e, nil
	}
}

type amount struct {
	value float64
	unit  string
}

// growthToday is how much each running total grew since midnight. Like Home
// Assistant, only a drop of more than 10% counts as a reset to zero; smaller
// dips (meters glitching after being unavailable) are ignored.
func growthToday(ctx context.Context, c *config.HomeAssistant, ids []string, loc *time.Location) (map[string]amount, error) {
	growth := map[string]amount{}
	if len(ids) == 0 {
		return growth, nil
	}
	now := time.Now().In(loc)
	midnight := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	q := url.Values{"filter_entity_id": {strings.Join(ids, ",")}, "minimal_response": {""}}
	// minimal_response still includes the entity and attributes on each
	// series' first state
	var history [][]struct {
		EntityID   string `json:"entity_id"`
		State      string `json:"state"`
		Attributes struct {
			Unit string `json:"unit_of_measurement"`
		} `json:"attributes"`
	}
	if err := ha(ctx, c, "history/period/"+midnight.UTC().Format(time.RFC3339)+"?"+q.Encode(), &history); err != nil {
		return nil, err
	}
	for _, series := range history {
		if len(series) == 0 {
			continue
		}
		states := make([]string, len(series))
		for i, s := range series {
			states[i] = s.State
		}
		growth[series[0].EntityID] = amount{grown(states), series[0].Attributes.Unit}
	}
	return growth, nil
}

// grown is how much a running total grew over its states.
func grown(states []string) float64 {
	total, previous, seen := 0.0, 0.0, false
	for _, s := range states {
		value, err := strconv.ParseFloat(s, 64)
		if err != nil || math.IsInf(value, 0) || math.IsNaN(value) {
			continue
		}
		if seen {
			switch {
			case value >= previous:
				total += value - previous
			case value < previous*0.9:
				total += value
			default:
				continue
			}
		}
		previous, seen = value, true
	}
	return total
}

func ha(ctx context.Context, c *config.HomeAssistant, path string, v any) error {
	return getJSON(ctx, strings.TrimSuffix(c.URL, "/")+"/api/"+path,
		http.Header{"Authorization": {"Bearer " + c.Token}}, v)
}

// getJSON fetches JSON. Errors name the URL without its query, which can
// be long.
func getJSON(ctx context.Context, rawURL string, header http.Header, v any) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	for k, vs := range header {
		req.Header[k] = vs
	}
	short := req.URL.Scheme + "://" + req.URL.Host + req.URL.Path
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		var urlErr *url.Error
		if errors.As(err, &urlErr) {
			err = urlErr.Err
		}
		return fmt.Errorf("%s: %w", short, err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(res.Body, 512))
		return fmt.Errorf("%s: %s %s", short, res.Status, strings.TrimSpace(string(body)))
	}
	if err := json.NewDecoder(res.Body).Decode(v); err != nil {
		return fmt.Errorf("%s: %w", short, err)
	}
	return nil
}

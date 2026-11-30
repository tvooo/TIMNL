package source

import (
	"context"
	"fmt"
	"log"
	"slices"
	"sort"
	"time"

	"github.com/emersion/go-ical"
	"github.com/emersion/go-webdav/caldav"

	"github.com/tvooo/timnl/internal/config"
)

type Event struct {
	ID       string    `json:"id"`
	Title    string    `json:"title"`
	Start    time.Time `json:"start"`
	End      time.Time `json:"end"`
	AllDay   bool      `json:"allDay"`
	Location string    `json:"location,omitempty"`
}

type Calendar struct {
	// Sorted by start.
	Events []Event `json:"events"`
}

// FetchCalendar fetches events from a week ago to two weeks ahead. The
// server expands recurring events into their occurrences.
func FetchCalendar(c *config.Calendar, loc *time.Location) func(context.Context) (Calendar, error) {
	return func(ctx context.Context) (Calendar, error) {
		client, all, err := calendars(ctx, c.DAV)
		if err != nil {
			return Calendar{}, err
		}
		selected, err := selectCalendars(all, c.Calendars)
		if err != nil {
			return Calendar{}, err
		}

		now := time.Now()
		start, end := now.AddDate(0, 0, -7), now.AddDate(0, 0, 14)
		var cal Calendar
		for _, sel := range selected {
			objects, err := client.QueryCalendar(ctx, sel.Path, &caldav.CalendarQuery{
				CompRequest: caldav.CalendarCompRequest{Expand: &caldav.CalendarExpandRequest{Start: start, End: end}},
				CompFilter: caldav.CompFilter{Name: "VCALENDAR", Comps: []caldav.CompFilter{
					{Name: "VEVENT", Start: start, End: end},
				}},
			})
			if err != nil {
				return Calendar{}, fmt.Errorf("%s: %w", sel.Name, err)
			}
			for _, obj := range objects {
				for _, e := range obj.Data.Events() {
					event, err := parseEvent(e, loc)
					if err != nil {
						log.Printf("[calendar] skipping event in %s: %v", obj.Path, err)
						continue
					}
					if event.Start.Before(end) && event.End.After(start) {
						cal.Events = append(cal.Events, event)
					}
				}
			}
		}
		sort.SliceStable(cal.Events, func(i, j int) bool { return cal.Events[i].Start.Before(cal.Events[j].Start) })
		return cal, nil
	}
}

func selectCalendars(all []caldav.Calendar, names []string) ([]caldav.Calendar, error) {
	if len(all) == 0 {
		return nil, fmt.Errorf("no calendars found")
	}
	if len(names) == 0 {
		return all[:1], nil
	}
	var selected []caldav.Calendar
	for _, name := range names {
		i := slices.IndexFunc(all, func(c caldav.Calendar) bool { return c.Name == name })
		if i < 0 {
			log.Printf("[calendar] calendar %q not found", name)
			continue
		}
		selected = append(selected, all[i])
	}
	if len(selected) == 0 {
		return nil, fmt.Errorf("none of the calendars %q found", names)
	}
	return selected, nil
}

func parseEvent(e ical.Event, loc *time.Location) (Event, error) {
	title, _ := e.Props.Text(ical.PropSummary)
	if title == "" {
		return Event{}, fmt.Errorf("no summary")
	}
	start, allDay, err := dateTime(e.Props, ical.PropDateTimeStart, loc)
	if err != nil {
		return Event{}, err
	}
	var end time.Time
	if e.Props.Get(ical.PropDateTimeEnd) != nil {
		if end, _, err = dateTime(e.Props, ical.PropDateTimeEnd, loc); err != nil {
			return Event{}, err
		}
	} else if p := e.Props.Get(ical.PropDuration); p != nil {
		d, err := p.Duration()
		if err != nil {
			return Event{}, err
		}
		end = start.Add(d)
	} else if allDay {
		end = start.AddDate(0, 0, 1)
	} else {
		end = start
	}
	uid, _ := e.Props.Text(ical.PropUID)
	location, _ := e.Props.Text(ical.PropLocation)
	return Event{
		ID:       uid + "-" + start.Format(time.RFC3339),
		Title:    title,
		Start:    start,
		End:      end,
		AllDay:   allDay,
		Location: location,
	}, nil
}

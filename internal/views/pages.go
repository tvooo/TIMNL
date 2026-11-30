// Package views renders the dashboard pages as HTML, sized to the panel.
package views

import (
	"cmp"
	"embed"
	"slices"
	"strconv"
	"time"

	"github.com/a-h/templ"

	"github.com/tvooo/timnl/internal/source"
)

//go:generate go tool templ generate

// Static holds the stylesheet and font, served under /static/.
//
//go:embed static
var Static embed.FS

const (
	Width  = 800
	Height = 480
)

// Data is everything a page can show.
type Data struct {
	// In the configured timezone.
	Now      time.Time
	Calendar source.Snapshot[source.Calendar]
	Tasks    source.Snapshot[source.Tasks]
	Weather  source.Snapshot[source.Weather]
	Energy   source.Snapshot[source.Energy]
	// Last reported by the device, nil until it first does.
	BatteryPercent *int
}

type page struct {
	// Edge to edge, without the footer.
	fullBleed bool
	body      func(Data) templ.Component
}

var pages = map[string]page{
	"agenda": {body: agenda},
	"week":   {body: week},
	"energy": {body: energy},
	"test":   {fullBleed: true, body: func(Data) templ.Component { return test() }},
}

func Exists(name string) bool {
	_, ok := pages[name]
	return ok
}

func Names() []string {
	names := make([]string, 0, len(pages))
	for name := range pages {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// Page renders the named page as a complete HTML document.
func Page(name string, d Data) templ.Component {
	p := pages[name]
	return document(p.fullBleed, p.body(d), d)
}

// problem says why a source has no data.
func problem[T any](s source.Snapshot[T]) string {
	if s.Err != nil {
		return s.Err.Error()
	}
	return "not fetched yet"
}

func (d Data) local(t time.Time) time.Time { return t.In(d.Now.Location()) }

func (d Data) today() time.Time { return midnight(d.Now) }

// day is the start of the local day t falls on.
func (d Data) day(t time.Time) time.Time { return midnight(d.local(t)) }

// upcomingHours is the hourly forecast from the current hour on.
func (d Data) upcomingHours(n int) []source.HourlyForecast {
	if !d.Weather.OK {
		return nil
	}
	hour := d.Now.Format("2006-01-02T15")
	var hours []source.HourlyForecast
	for _, h := range d.Weather.Value.Hourly {
		if len(hours) < n && len(h.Time) >= 13 && h.Time[:13] >= hour {
			hours = append(hours, h)
		}
	}
	return hours
}

func (d Data) forecast(day time.Time) (source.DailyForecast, bool) {
	if d.Weather.OK {
		date := day.Format("2006-01-02")
		for _, f := range d.Weather.Value.Daily {
			if f.Date == date {
				return f, true
			}
		}
	}
	return source.DailyForecast{}, false
}

type dayItems struct {
	events []source.Event
	tasks  []source.Task
}

func (a dayItems) empty() bool { return len(a.events) == 0 && len(a.tasks) == 0 }

type agendaData struct {
	overdue         []source.Task
	today, tomorrow dayItems
	// Today's events that are over, shown at the bottom.
	past []source.Event
}

func (d Data) agenda() agendaData {
	var a agendaData
	today := d.today()
	tomorrow := today.AddDate(0, 0, 1)
	for _, e := range d.Calendar.Value.Events {
		switch d.day(e.Start) {
		case today:
			if !e.AllDay && !e.End.After(d.Now) {
				a.past = append(a.past, e)
			} else {
				a.today.events = append(a.today.events, e)
			}
		case tomorrow:
			a.tomorrow.events = append(a.tomorrow.events, e)
		}
	}
	// Tasks without a due date aren't shown.
	for _, t := range d.Tasks.Value.Tasks {
		if t.Due == nil {
			continue
		}
		switch due := d.day(*t.Due); {
		case due.Before(today):
			a.overdue = append(a.overdue, t)
		case due.Equal(today):
			a.today.tasks = append(a.today.tasks, t)
		case due.Equal(tomorrow):
			a.tomorrow.tasks = append(a.tomorrow.tasks, t)
		}
	}
	return a
}

type weekData struct {
	// Monday to Sunday of this week.
	days     []time.Time
	events   map[time.Time][]source.Event
	nextWeek []source.Event
}

func (d Data) week() weekData {
	today := d.today()
	monday := today.AddDate(0, 0, -((int(today.Weekday()) + 6) % 7))
	nextMonday := monday.AddDate(0, 0, 7)
	w := weekData{events: map[time.Time][]source.Event{}}
	for i := range 7 {
		w.days = append(w.days, monday.AddDate(0, 0, i))
	}
	for _, e := range d.Calendar.Value.Events {
		switch day := d.day(e.Start); {
		case !day.Before(nextMonday) && day.Before(nextMonday.AddDate(0, 0, 7)):
			w.nextWeek = append(w.nextWeek, e)
		case !day.Before(monday) && day.Before(nextMonday):
			w.events[day] = append(w.events[day], e)
		}
	}
	return w
}

// Black-and-white pixel tiles for the breakdown, darkest first. Drawn 1:1,
// the panel shows them crisp instead of rounding to its grey levels.
var dithers = [][]string{
	{"#"},
	{"#.", ".#"},
	{"####", "#...", "#...", "#..."},
	{"##....", "#....#", "....##", "...##.", "..##..", ".##..."},
	{"##..", "##..", "....", "...."},
	{"#..", "...", "..."},
}

// Consumers smaller than this share of the total fold into "Other".
const minShare = 0.03

type segment struct {
	name  string
	usage float64
	fill  string
	// Left edge, in percent of the bar.
	x, width float64
}

func breakdown(consumers []source.Consumer, total float64) []segment {
	sorted := slices.Clone(consumers)
	slices.SortStableFunc(sorted, func(a, b source.Consumer) int { return cmp.Compare(b.Usage, a.Usage) })
	var parts []segment
	shown := 0.0
	for _, c := range sorted {
		if len(parts) == len(dithers) || c.Usage < total*minShare {
			continue
		}
		parts = append(parts, segment{name: c.Name, usage: c.Usage, fill: "url(#dither-" + strconv.Itoa(len(parts)) + ")"})
		shown += c.Usage
	}
	if rest := total - shown; rest > 0 {
		parts = append(parts, segment{name: "Other", usage: rest, fill: "white"})
	}
	x := 0.0
	for i := range parts {
		parts[i].x = x
		parts[i].width = parts[i].usage / total * 100
		x += parts[i].width
	}
	return parts
}

// totalCost is the sum of all meters' costs, if all are known.
func totalCost(meters []source.Meter) (float64, bool) {
	total := 0.0
	for _, m := range meters {
		if m.Cost == nil {
			return 0, false
		}
		total += *m.Cost
	}
	return total, true
}

func electricity(meters []source.Meter) (source.Meter, bool) {
	i := slices.IndexFunc(meters, func(m source.Meter) bool { return m.Label == "Electricity" })
	if i < 0 {
		return source.Meter{}, false
	}
	return meters[i], true
}

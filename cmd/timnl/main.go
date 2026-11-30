// Command timnl serves a kitchen dashboard to a TRMNL e-paper device.
package main

import (
	"context"
	"flag"
	"fmt"
	"html/template"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/tvooo/timnl/internal/config"
	"github.com/tvooo/timnl/internal/render"
	"github.com/tvooo/timnl/internal/source"
	"github.com/tvooo/timnl/internal/trmnl"
	"github.com/tvooo/timnl/internal/views"
)

func main() {
	configPath := flag.String("config", "config.yaml", "config file")
	flag.Parse()
	log.SetFlags(0)
	if err := run(*configPath); err != nil {
		log.Fatal(err)
	}
}

func run(configPath string) error {
	cfg, err := config.Load(configPath)
	if err != nil {
		return err
	}
	for _, p := range cfg.Pages {
		if !views.Exists(p) {
			return fmt.Errorf("pages: unknown page %q, have %v", p, views.Names())
		}
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	loc := cfg.Location
	calendar := source.Unconfigured[source.Calendar]("calendar")
	if c := cfg.Calendar; c != nil {
		calendar = &source.Source[source.Calendar]{Name: "calendar", Interval: c.Interval, Fetch: source.FetchCalendar(c, loc)}
	}
	tasks := source.Unconfigured[source.Tasks]("tasks")
	if c := cfg.Tasks; c != nil {
		tasks = &source.Source[source.Tasks]{Name: "tasks", Interval: c.Interval, Fetch: source.FetchTasks(c, loc)}
	}
	energy := source.Unconfigured[source.Energy]("energy")
	if c := cfg.HomeAssistant; c != nil {
		energy = &source.Source[source.Energy]{Name: "energy", Interval: c.Interval, Fetch: source.FetchEnergy(c, loc)}
	}
	weather := source.Unconfigured[source.Weather]("weather")
	if c := cfg.Weather; c != nil {
		weather = &source.Source[source.Weather]{Name: "weather", Interval: c.Interval, Fetch: source.FetchWeather(c, loc)}
	}
	go calendar.Run(ctx, cfg.StateDir)
	go tasks.Run(ctx, cfg.StateDir)
	go energy.Run(ctx, cfg.StateDir)
	go weather.Run(ctx, cfg.StateDir)

	ln, err := net.Listen("tcp", cfg.Listen)
	if err != nil {
		return err
	}
	chromium := render.Chromium{
		Path:    cfg.Chromium,
		BaseURL: fmt.Sprintf("http://127.0.0.1:%d", ln.Addr().(*net.TCPAddr).Port),
	}

	// path is a preview URL path, e.g. "/preview/week"
	panelPNG := func(ctx context.Context, path string) ([]byte, error) {
		img, err := chromium.Screenshot(ctx, path)
		if err != nil {
			return nil, err
		}
		return render.PanelPNG(img)
	}
	device := &trmnl.Server{
		Pages:       cfg.Pages,
		RefreshRate: cfg.TRMNL.RefreshRate,
		WipeHour:    cfg.TRMNL.WipeHour,
		Location:    loc,
		StateDir:    cfg.StateDir,
		Render: func(ctx context.Context, page string) ([]byte, error) {
			return panelPNG(ctx, "/preview/"+page)
		},
	}

	data := func(now time.Time) views.Data {
		return views.Data{
			Now:            now.In(loc),
			Calendar:       calendar.Get(),
			Tasks:          tasks.Get(),
			Weather:        weather.Get(),
			Energy:         energy.Get(),
			BatteryPercent: device.BatteryPercent(),
		}
	}

	mux := http.NewServeMux()
	device.Register(mux)
	static, _ := fs.Sub(views.Static, "static")
	mux.Handle("GET /static/", http.StripPrefix("/static/", http.FileServerFS(static)))
	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, r *http.Request) {
		index.Execute(w, map[string]any{"Pages": views.Names(), "Rotation": cfg.Pages})
	})
	// Pages as HTML, and as the PNG the device gets with a .png suffix.
	// ?now=2026-11-25T08:00:00+01:00 shows a page at another time.
	mux.HandleFunc("GET /preview/{page}", func(w http.ResponseWriter, r *http.Request) {
		name, asPNG := strings.CutSuffix(r.PathValue("page"), ".png")
		if !views.Exists(name) {
			http.NotFound(w, r)
			return
		}
		if asPNG {
			path := "/preview/" + name
			if r.URL.RawQuery != "" {
				path += "?" + r.URL.RawQuery
			}
			png, err := panelPNG(r.Context(), path)
			if err != nil {
				log.Printf("[preview] %s: %v", name, err)
				http.Error(w, err.Error(), http.StatusInternalServerError)
				return
			}
			w.Header().Set("Content-Type", "image/png")
			w.Write(png)
			return
		}
		now := time.Now()
		if s := r.URL.Query().Get("now"); s != "" {
			t, err := time.Parse(time.RFC3339, s)
			if err != nil {
				http.Error(w, "now: "+err.Error(), http.StatusBadRequest)
				return
			}
			now = t
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		views.Page(name, data(now)).Render(r.Context(), w)
	})

	srv := &http.Server{Handler: logErrors(mux), ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(shutdown)
	}()
	log.Printf("listening on %s, pages %v", ln.Addr(), cfg.Pages)
	if err := srv.Serve(ln); err != http.ErrServerClosed {
		return err
	}
	return nil
}

var index = template.Must(template.New("").Funcs(template.FuncMap{"contains": slices.Contains[[]string]}).Parse(`<!DOCTYPE html>
<title>TIMNL</title>
<ul>{{range .Pages}}
<li><a href="/preview/{{.}}">{{.}}</a> (<a href="/preview/{{.}}.png">png</a>){{if not (contains $.Rotation .)}} – not in rotation{{end}}
{{end}}</ul>
`))

// logErrors logs requests answered with an error status.
func logErrors(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		h.ServeHTTP(rec, r)
		if rec.status >= 400 {
			log.Printf("%s %s → %d", r.Method, r.URL, rec.status)
		}
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(status int) {
	r.status = status
	r.ResponseWriter.WriteHeader(status)
}

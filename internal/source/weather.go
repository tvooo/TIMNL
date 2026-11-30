package source

import (
	"context"
	"fmt"
	"net/url"
	"strconv"
	"time"

	"github.com/tvooo/timnl/internal/config"
)

// Times are local wall-clock strings as Open-Meteo sends them
// ("2026-08-04T09:45"), so comparing prefixes can't shift across timezones.
type Weather struct {
	Current struct {
		Time        string  `json:"time"`
		Temperature float64 `json:"temperature"`
		WeatherCode int     `json:"weatherCode"`
	} `json:"current"`
	Hourly []HourlyForecast `json:"hourly"`
	Daily  []DailyForecast  `json:"daily"`
}

type HourlyForecast struct {
	Time        string  `json:"time"`
	Temperature float64 `json:"temperature"`
	WeatherCode int     `json:"weatherCode"`
}

type DailyForecast struct {
	Date           string  `json:"date"`
	TemperatureMax float64 `json:"temperatureMax"`
	TemperatureMin float64 `json:"temperatureMin"`
	WeatherCode    int     `json:"weatherCode"`
}

func FetchWeather(c *config.Weather, loc *time.Location) func(context.Context) (Weather, error) {
	return func(ctx context.Context) (Weather, error) {
		q := url.Values{
			"latitude":        {strconv.FormatFloat(c.Latitude, 'f', -1, 64)},
			"longitude":       {strconv.FormatFloat(c.Longitude, 'f', -1, 64)},
			"current_weather": {"true"},
			"hourly":          {"temperature_2m,weathercode"},
			"daily":           {"temperature_2m_max,temperature_2m_min,weathercode"},
			"timezone":        {loc.String()},
			"forecast_days":   {"7"},
		}
		var res struct {
			CurrentWeather struct {
				Time        string  `json:"time"`
				Temperature float64 `json:"temperature"`
				WeatherCode int     `json:"weathercode"`
			} `json:"current_weather"`
			Hourly struct {
				Time        []string  `json:"time"`
				Temperature []float64 `json:"temperature_2m"`
				WeatherCode []int     `json:"weathercode"`
			} `json:"hourly"`
			Daily struct {
				Time    []string  `json:"time"`
				Max     []float64 `json:"temperature_2m_max"`
				Min     []float64 `json:"temperature_2m_min"`
				Weather []int     `json:"weathercode"`
			} `json:"daily"`
		}
		if err := getJSON(ctx, "https://api.open-meteo.com/v1/forecast?"+q.Encode(), nil, &res); err != nil {
			return Weather{}, err
		}
		h, d := res.Hourly, res.Daily
		if len(h.Temperature) != len(h.Time) || len(h.WeatherCode) != len(h.Time) ||
			len(d.Max) != len(d.Time) || len(d.Min) != len(d.Time) || len(d.Weather) != len(d.Time) {
			return Weather{}, fmt.Errorf("open-meteo: series of different lengths")
		}

		var w Weather
		w.Current.Time = res.CurrentWeather.Time
		w.Current.Temperature = res.CurrentWeather.Temperature
		w.Current.WeatherCode = res.CurrentWeather.WeatherCode
		for i, t := range h.Time {
			w.Hourly = append(w.Hourly, HourlyForecast{t, h.Temperature[i], h.WeatherCode[i]})
		}
		for i, t := range d.Time {
			w.Daily = append(w.Daily, DailyForecast{t, d.Max[i], d.Min[i], d.Weather[i]})
		}
		return w, nil
	}
}

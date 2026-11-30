package views

import (
	"testing"
	"time"
)

func TestFixed(t *testing.T) {
	for _, tc := range []struct {
		x        float64
		decimals int
		want     string
	}{
		{2.5, 0, "3"},
		{0.125, 2, "0.13"},
		{1.005, 2, "1.00"}, // 1.005 is 1.00499… in binary
		{6.11999511719, 2, "6.12"},
		{0.004, 2, "0.00"},
		{-2.5, 0, "-3"},
		{123.456, 1, "123.5"},
	} {
		if got := fixed(tc.x, tc.decimals); got != tc.want {
			t.Errorf("fixed(%v, %d) = %q, want %q", tc.x, tc.decimals, got, tc.want)
		}
	}
}

func TestRound(t *testing.T) {
	for x, want := range map[float64]int{2.5: 3, -2.5: -2, -0.4: 0, -0.6: -1, 6.4: 6} {
		if got := round(x); got != want {
			t.Errorf("round(%v) = %d, want %d", x, got, want)
		}
	}
}

func TestEuros(t *testing.T) {
	for x, want := range map[float64]string{
		2.1345: "2,13 €", 1234.5: "1.234,50 €", 1234567: "1.234.567,00 €", -0.5: "-0,50 €",
	} {
		if got := euros(x); got != want {
			t.Errorf("euros(%v) = %q, want %q", x, got, want)
		}
	}
}

func TestDates(t *testing.T) {
	loc, _ := time.LoadLocation("Europe/Amsterdam")
	start := time.Date(2026, 3, 3, 20, 0, 0, 0, loc)
	if got := endTime(start, start.Add(time.Hour)); got != "21:00" {
		t.Errorf("same-day end = %q", got)
	}
	if got := endTime(start, start.Add(5*time.Hour)); got != "4. März, 01:00" {
		t.Errorf("next-day end = %q", got)
	}
	if got := timestamp(time.Date(2026, 1, 3, 4, 5, 6, 0, loc)); got != "3.1.2026, 04:05:06" {
		t.Errorf("timestamp = %q", got)
	}
}

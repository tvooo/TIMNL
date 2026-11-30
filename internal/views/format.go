package views

import (
	"context"
	"fmt"
	"html"
	"io"
	"math"
	"math/big"
	"strings"
	"time"

	"github.com/a-h/templ"
)

// round rounds half up, as the panel's pages always have (-2.5 → -2).
func round(x float64) int {
	return int(math.Floor(x + 0.5))
}

// fixed formats x with the given decimals, rounding the exact value half
// away from zero (2.5 → "3"), unlike strconv's half-to-even.
func fixed(x float64, decimals int) string {
	sign := ""
	if x < 0 {
		sign, x = "-", -x
	}
	scale := new(big.Int).Exp(big.NewInt(10), big.NewInt(int64(decimals)), nil)
	r := new(big.Rat).SetFloat64(x)
	r.Mul(r, new(big.Rat).SetInt(scale))
	r.Add(r, big.NewRat(1, 2))
	n := new(big.Int).Quo(r.Num(), r.Denom()).String()
	if decimals == 0 {
		return sign + n
	}
	if len(n) <= decimals {
		n = strings.Repeat("0", decimals-len(n)+1) + n
	}
	return sign + n[:len(n)-decimals] + "." + n[len(n)-decimals:]
}

// usage formats Home Assistant's raw sensor floats (gas arrives as
// 6.11999511719) with fewer decimals the larger they get.
func usage(x float64) string {
	switch m := math.Abs(x); {
	case m >= 100:
		return fixed(x, 0)
	case m >= 10:
		return fixed(x, 1)
	default:
		return fixed(x, 2)
	}
}

// euros formats like de-DE currency: "1.234,50 €".
func euros(x float64) string {
	s := fixed(x, 2)
	sign := ""
	if strings.HasPrefix(s, "-") {
		sign, s = "-", s[1:]
	}
	whole, frac, _ := strings.Cut(s, ".")
	var b strings.Builder
	for i, c := range whole {
		if i > 0 && (len(whole)-i)%3 == 0 {
			b.WriteByte('.')
		}
		b.WriteRune(c)
	}
	return sign + b.String() + "," + frac + " €"
}

func clock(t time.Time) string {
	return t.Format("15:04")
}

var germanMonths = [...]string{"Jan.", "Feb.", "März", "Apr.", "Mai", "Juni", "Juli", "Aug.", "Sept.", "Okt.", "Nov.", "Dez."}

// endTime is an event's end, with the date when it ends on another day.
func endTime(start, end time.Time) string {
	if sameDay(start, end) {
		return clock(end)
	}
	return fmt.Sprintf("%d. %s, %s", end.Day(), germanMonths[end.Month()-1], clock(end))
}

// timestamp formats like de-DE: "3.1.2026, 04:05:06".
func timestamp(t time.Time) string {
	return fmt.Sprintf("%d.%d.%d, %s", t.Day(), t.Month(), t.Year(), t.Format("15:04:05"))
}

func midnight(t time.Time) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, t.Location())
}

func sameDay(a, b time.Time) bool {
	return a.Year() == b.Year() && a.YearDay() == b.YearDay()
}

// text writes parts as separate text nodes. Chrome shapes each node on its
// own, which shifts antialiasing by subpixels; this keeps the output
// identical to the React version, which rendered interpolations that way.
func text(parts ...string) templ.Component {
	return templ.ComponentFunc(func(_ context.Context, w io.Writer) error {
		for i, p := range parts {
			if i > 0 {
				if _, err := io.WriteString(w, "<!-- -->"); err != nil {
					return err
				}
			}
			if _, err := io.WriteString(w, html.EscapeString(p)); err != nil {
				return err
			}
		}
		return nil
	})
}

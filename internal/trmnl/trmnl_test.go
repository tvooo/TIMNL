package trmnl

import "testing"

func TestBatteryPercent(t *testing.T) {
	for v, want := range map[float64]int{4.3: 100, 4.2: 100, 3.95: 73, 3.8: 50, 3.45: 3, 3.3: 0} {
		if got := batteryPercent(v); got != want {
			t.Errorf("batteryPercent(%v) = %d, want %d", v, got, want)
		}
	}
}

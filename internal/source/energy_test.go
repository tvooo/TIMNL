package source

import "testing"

func TestGrown(t *testing.T) {
	for _, tc := range []struct {
		states []string
		want   float64
	}{
		{[]string{"10", "12", "15"}, 5},
		{[]string{"10", "unavailable", "", "12"}, 2},
		// A drop of more than 10% is a reset to zero
		{[]string{"10", "12", "1", "3"}, 5},
		// Smaller dips are glitches, measured from the value before them
		{[]string{"10", "12", "11.5", "13"}, 3},
		{nil, 0},
	} {
		if got := grown(tc.states); got != tc.want {
			t.Errorf("grown(%q) = %v, want %v", tc.states, got, tc.want)
		}
	}
}

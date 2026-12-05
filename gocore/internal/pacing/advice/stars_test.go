package advice_test

import (
	"testing"

	"github.com/suppressio/aipermiler/gocore/internal/pacing/advice"
)

// R-5: the edges of the star bands, on the exact average (I-4).
func TestStarsEdges(t *testing.T) {
	t.Parallel()

	for average, want := range map[float64]int{0: 5, 0.1: 5, 0.1001: 4, 0.25: 4, 0.2501: 3, 0.5: 3, 0.5001: 2, 0.75: 2, 0.76: 1, 1: 1} {
		if got := advice.Stars(average); got != want {
			t.Errorf("average %v = %d stars, want %d", average, got, want)
		}
	}
}

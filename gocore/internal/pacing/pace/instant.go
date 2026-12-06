package pace

import (
	"slices"
	"time"

	"github.com/suppressio/aipermiler/gocore/internal/pacing/history"
)

// instantLookback is how far back the instant pace looks (D-3.11).
const instantLookback = time.Hour

// minInstantSpan is the shortest time between two samples that gives a pace;
// closer ones are provider rounding on a tiny interval (D-3.11).
const minInstantSpan = 5 * time.Minute

// InstantPace returns the pace v in pp/h over the last hour (D-3.11), and false
// when it cannot be measured.
//
// The newest sample at or before now is compared with the anchor: the last
// sample at or before now-1h but not older than now-2h; without one, the oldest
// sample inside the last hour. When used goes down inside that span (a reset),
// the anchor is the first sample after the last drop instead: the samples
// before it are not compared (#361). It is false with fewer than 2 samples in
// the span or when less than 5 minutes separate them. Samples after now are
// ignored; the input is not modified.
func InstantPace(samples []history.Reading, now time.Time) (float64, bool) {
	span, ok := instantSpan(samples, now)
	if !ok {
		return 0, false
	}
	if span.dropped() {
		span, ok = span.afterReset()
		if !ok {
			return 0, false
		}
	}
	return span.pace(), true
}

// instantWindow is what one instant pace spans: the samples up to now, sorted,
// and the indexes of its anchor and of the newest sample.
type instantWindow struct {
	points         []history.Reading
	anchor, latest int
}

// hours is the time the pace spans, from the anchor to the newest sample.
func (w instantWindow) hours() float64 {
	return w.points[w.latest].At.Sub(w.points[w.anchor].At).Hours()
}

// pace is v (D-3.11): never negative, the span has no drop.
func (w instantWindow) pace() float64 {
	return (w.points[w.latest].Used - w.points[w.anchor].Used) / w.hours()
}

// dropped reports whether used goes down between two samples of the span.
func (w instantWindow) dropped() bool {
	for i := w.anchor + 1; i <= w.latest; i++ {
		if w.points[i].Used < w.points[i-1].Used {
			return true
		}
	}
	return false
}

// afterReset moves the anchor of a dropped span to the first sample after its
// last drop (D-3.11, #361), false when what remains is too short.
func (w instantWindow) afterReset() (instantWindow, bool) {
	anchor := w.anchor
	for i := w.anchor + 1; i <= w.latest; i++ {
		if w.points[i].Used < w.points[i-1].Used {
			anchor = i
		}
	}
	w.anchor = anchor
	if w.tooShort() {
		return instantWindow{}, false
	}
	return w, true
}

// tooShort reports whether the span cannot give a pace (D-3.11): the anchor is
// the newest sample itself, or less than 5 minutes separate them.
func (w instantWindow) tooShort() bool {
	return w.anchor == w.latest || w.points[w.latest].At.Sub(w.points[w.anchor].At) < minInstantSpan
}

// instantSpan finds the span of the instant pace at now (D-3.11), false when
// the pace cannot be measured.
func instantSpan(samples []history.Reading, now time.Time) (instantWindow, bool) {
	points := make([]history.Reading, 0, len(samples))
	for _, sample := range samples {
		if !sample.At.After(now) {
			points = append(points, sample)
		}
	}
	if len(points) < 2 {
		return instantWindow{}, false
	}
	slices.SortStableFunc(points, func(a, b history.Reading) int { return a.At.Compare(b.At) })

	latest := len(points) - 1
	cutoff := now.Add(-instantLookback)
	anchor := -1
	for i := latest; i >= 0; i-- {
		if points[i].At.After(cutoff) {
			anchor = i // the oldest inside the last hour, unless an older anchor is found
			continue
		}
		if !points[i].At.Before(cutoff.Add(-instantLookback)) {
			anchor = i
		}
		break
	}
	if anchor < 0 {
		return instantWindow{}, false
	}
	span := instantWindow{points: points, anchor: anchor, latest: latest}
	if span.tooShort() {
		return instantWindow{}, false
	}
	return span, true
}

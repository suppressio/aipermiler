package pace_test

import (
	"testing"

	"github.com/suppressio/aipermiler/gocore/internal/pacing/pace"
)

// Called through a package variable so the compiler cannot inline it: once
// inlined, constant folding or memory operands can hide the fused
// multiply-add this test is about.
var projection = pace.Projection

// Projection rounds the product before the sum on every architecture
// (HYP#368): a fused multiply-add (arm64, amd64 v3) would give
// 4.8999999999999995 and documents generated there would differ from the
// fixtures written on amd64.
func TestProjectionRoundsTheSameOnEveryArchitecture(t *testing.T) {
	t.Parallel()

	if got := projection(1, 9.0/5, true, 13.0/6); got != 4.9 {
		t.Fatalf("Projection = %v; want exactly 4.9", got)
	}
}

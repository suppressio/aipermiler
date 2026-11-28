package advice_test

import (
	"encoding/json"
	"os"
	"slices"
	"testing"

	"github.com/suppressio/aipermiler/gocore/internal/pacing/advice"
)

// The parameter names of every tip key, as the snapshot sends them, are the
// contract fixture service/tip-params.json: the app maps them to its texts
// (main/serviceSnapshot.ts, #376) and its test reads the same file, so a name
// changed here without the fixture fails this test, and one changed in the
// fixture without the app fails the app's.
func TestTipParamsMatchContract(t *testing.T) {
	t.Parallel()

	data, err := os.ReadFile("../../../contract/v1/service/tip-params.json")
	if err != nil {
		t.Fatal(err)
	}
	var doc struct {
		Tips map[advice.TipKey][]string `json:"tips"`
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		t.Fatal(err)
	}
	want := doc.Tips

	inputs := []advice.TipInput{
		// autonomy, rating, nearReset, cause
		{
			Used: 80, Autonomy: 1, HasAutonomy: true, WorkingUnitsToReset: 2,
			Rating: &advice.Rating{Stars: 5, Average: 1.6}, DaysToReset: 1.5, HasDaysToReset: true,
			Cause: &advice.Cause{HighPercent: 70, LowPercent: 20, Days: 6},
		},
		// nearResetToday
		{Used: 80, DaysToReset: 0.5, HasDaysToReset: true},
	}
	got := map[advice.TipKey][]string{}
	for _, in := range inputs {
		for _, tip := range advice.TipCandidates(in) {
			names := make([]string, 0, len(tip.Params))
			for name := range tip.Params {
				names = append(names, name)
			}
			slices.Sort(names)
			got[tip.Key] = names
		}
	}
	if len(got) != len(want) {
		t.Fatalf("tip keys = %v, want %v", got, want)
	}
	for key, names := range want {
		if !slices.Equal(got[key], names) {
			t.Errorf("tip %s params = %v, want %v (contract/v1/service/tip-params.json)", key, got[key], names)
		}
	}
}

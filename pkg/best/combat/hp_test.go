package combat

import (
	"reflect"
	"testing"

	"github.com/br-lemes/golem/pkg/fight/group"
)

func TestAveragePostCombatHP(t *testing.T) {
	fighters := []group.Fighter{
		{Stats: group.Stats{HP: 100}},
		{Stats: group.Stats{HP: 200}},
	}
	results := []group.Result{
		{FinalHP: []float64{150, 80}},
		{FinalHP: []float64{60, 0}},
	}
	got := averagePostCombatHP(fighters, results)
	if !reflect.DeepEqual(got, []float64{80, 40.5}) {
		t.Fatalf("average post-combat HP = %v", got)
	}
}

package group

import (
	"math/rand"
	"reflect"
	"testing"
)

func TestSimulateManySkipLogsPreservesResults(t *testing.T) {
	fighters := []Fighter{{
		Stats: Stats{HP: 200, AttackFire: 20, CriticalStrike: 30},
	}}
	monster := Monster{
		Stats: Stats{HP: 100, AttackWater: 10},
		HP:    100,
		MaxHP: 100,
	}
	withLogs := SimulateMany(fighters, monster, SimulationOptions{
		Iterations: 20,
		RNG:        rand.New(rand.NewSource(1)).Float64,
	})
	withoutLogs := SimulateMany(fighters, monster, SimulationOptions{
		Iterations: 20,
		RNG:        rand.New(rand.NewSource(1)).Float64,
		SkipLogs:   true,
	})
	for index := range withLogs.Results {
		if len(withLogs.Results[index].Logs) == 0 || withoutLogs.Results[index].Logs != nil {
			t.Fatal("unexpected log output")
		}
		withLogs.Results[index].Logs = nil
	}
	if !reflect.DeepEqual(withLogs, withoutLogs) {
		t.Fatalf("results differ with logs disabled: %+v, %+v", withLogs, withoutLogs)
	}
}

package cache

import (
	"bytes"
	"fmt"
	"testing"

	"github.com/br-lemes/golem/pkg/models"
)

func TestCombatSimulationCache(t *testing.T) {
	initializeTestCache(t)
	SaveCombatSimulation(models.CombatSimulation{
		Key:     "group",
		Version: 1,
		Score:   []byte("summary"),
	})
	got, found := GetCombatSimulation("group", 1)
	if !found || !bytes.Equal(got.Score, []byte("summary")) {
		t.Fatalf("cached simulation = %+v, %t", got, found)
	}
	_, found = GetCombatSimulation("group", 2)
	if found {
		t.Fatal("simulation with wrong version was found")
	}
}

func TestCombatSimulationBatch(t *testing.T) {
	initializeTestCache(t)
	SaveCombatSimulation(models.CombatSimulation{
		Key:     "existing",
		Version: 1,
		Score:   []byte("old"),
	})
	batch := NewCombatSimulationBatch()
	defer batch.Close()
	existing, found := batch.Get("existing", 1)
	if !found || string(existing.Score) != "old" || existing.CreatedAt.IsZero() || batch.lookup == nil {
		t.Fatalf("prepared lookup = %+v, %t", existing, found)
	}
	batch.Save(models.CombatSimulation{
		Key:     "existing",
		Version: 2,
		Score:   []byte("new"),
	})
	existing, found = batch.Get("existing", 1)
	if !found || string(existing.Score) != "old" {
		t.Fatalf("previous version = %+v, %t", existing, found)
	}
	batch.Save(models.CombatSimulation{
		Key:     "pending",
		Version: 2,
		Score:   []byte("first"),
	})
	batch.Save(models.CombatSimulation{
		Key:     "pending",
		Version: 2,
		Score:   []byte("latest"),
	})
	pending, found := batch.Get("pending", 2)
	if !found || !bytes.Equal(pending.Score, []byte("latest")) {
		t.Fatalf("pending simulation = %+v, %t", pending, found)
	}
	_, found = GetCombatSimulation("pending", 2)
	if found {
		t.Fatal("simulation was persisted before flush")
	}
	_, found = batch.Get("missing", 2)
	if found {
		t.Fatal("missing simulation was found")
	}
	batch.Close()
	for key, want := range map[string]string{
		"existing": "new",
		"pending":  "latest",
	} {
		got, found := GetCombatSimulation(key, 2)
		if !found || string(got.Score) != want {
			t.Fatalf("cached %s = %+v, %t", key, got, found)
		}
	}
}

func TestCombatSimulationBatchFlushesAtLimit(t *testing.T) {
	initializeTestCache(t)
	batch := NewCombatSimulationBatch()
	defer batch.Close()
	for i := range combatSimulationBatchSize {
		batch.Save(models.CombatSimulation{
			Key:     fmt.Sprint(i),
			Version: 1,
			Score:   []byte("summary"),
		})
	}
	_, found := GetCombatSimulation("0", 1)
	if !found || len(batch.pending) != 0 {
		t.Fatal("batch was not flushed at the limit")
	}
}

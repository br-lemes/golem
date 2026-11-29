package resistance

import (
	"testing"

	"github.com/br-lemes/golem/pkg/schemas"
)

func TestElementDamage(t *testing.T) {
	got := elementDamage(100, 30)
	if got != 70 {
		t.Fatalf("elementDamage(100, 30) = %d, want 70", got)
	}
	got = elementDamage(16, 115)
	if got != 0 {
		t.Fatalf("elementDamage(16, 115) = %d, want 0", got)
	}
	got = elementDamage(0, 50)
	if got != 0 {
		t.Fatalf("elementDamage(0, 50) = %d, want 0", got)
	}
}

func TestTotalDamage(t *testing.T) {
	monster := schemas.MonsterSchema{AttackFire: 100, AttackEarth: 50}
	res := Totals{Fire: 20, Earth: 10}
	got := totalDamage(monster, res)
	if got != 125 {
		t.Fatalf("totalDamage = %d, want 125", got)
	}
}

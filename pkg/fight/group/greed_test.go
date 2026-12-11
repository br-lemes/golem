package group

import (
	"strings"
	"testing"
)

func TestPlayerGreedAwakensBeforeEvaluatingDamageThresholds(t *testing.T) {
	fighter := Fighter{
		Stats: Stats{HP: 100, AttackEarth: 1, Greed: 10, Initiative: 1},
	}
	monster := Monster{
		Name:  "Flameche",
		Stats: Stats{HP: 1000, AttackFire: 41, Initiative: 10, Burn: 20},
		HP:    1000,
		MaxHP: 1000,
	}

	combat := NewCombat([]Fighter{fighter}, monster, func() float64 { return 0.99 })
	result := combat.Run(20)
	joined := strings.Join(result.Logs, "\n")
	if strings.Contains(joined, "Turn 2: Greed empowers Character_1") {
		t.Fatalf("Greed was applied during its awakening turn: %s", joined)
	}
	if !strings.Contains(joined, "Greed empowers Character_1") {
		t.Fatalf("Greed never activated: %s", joined)
	}
	if !strings.Contains(joined, "Turn 3: Greed empowers Character_1") {
		t.Fatalf("Greed was not evaluated after the first monster turn: %s", joined)
	}
	if !strings.Contains(joined, "total +90%") {
		t.Fatalf("Greed did not include burn damage in the threshold calculation: %s", joined)
	}
}

func TestMonsterGreedUsesBoundedHPThresholds(t *testing.T) {
	fighter := Fighter{Stats: Stats{HP: 100, AttackEarth: 41, Initiative: 1}}
	monster := Monster{
		Name:  "Flameche",
		Stats: Stats{HP: 100, AttackFire: 1, Initiative: 10, Greed: 10},
		HP:    100,
		MaxHP: 100,
	}

	combat := NewCombat([]Fighter{fighter}, monster, func() float64 { return 0.99 })
	result := combat.Run(10)
	joined := strings.Join(result.Logs, "\n")
	if !strings.Contains(joined, "Turn 1: Greed awakens. The monster gains +10% damage each time it loses 10% max HP.") {
		t.Fatalf("monster Greed never awakened: %s", joined)
	}
	if !strings.Contains(joined, "Greed empowers the monster") {
		t.Fatalf("monster Greed never activated: %s", joined)
	}
	if !strings.Contains(joined, "total +80%") {
		t.Fatalf("monster Greed used an incorrect HP threshold: %s", joined)
	}
}

func TestMonsterGreedGroupsMultipleStacksInOneLog(t *testing.T) {
	monster := Monster{
		Stats:         Stats{HP: 100, Greed: 20},
		HP:            55,
		MaxHP:         100,
		GreedAwakened: true,
	}
	combat := NewCombat([]Fighter{{Stats: Stats{HP: 100}}}, monster, nil)
	logs := combat.updateMonsterGreed(2)
	want := "Turn 2: Greed empowers the monster (+80% damage, total +80%)."
	if len(logs) != 1 || logs[0] != want {
		t.Fatalf("greed logs = %v, want %q", logs, want)
	}
}

func TestMonsterGreedAwakensOnItsFirstTurnBeforeLoggingEarlyStacks(t *testing.T) {
	fighter := Fighter{
		Stats: Stats{HP: 5000, AttackEarth: 600, Initiative: 100},
	}
	monster := Monster{
		Name:  "Red Dragon",
		Stats: Stats{HP: 5000, AttackFire: 1, Initiative: 1, Greed: 20},
		HP:    5000,
		MaxHP: 5000,
	}

	combat := NewCombat([]Fighter{fighter}, monster, func() float64 { return 0 })
	result := combat.Run(4)
	joined := strings.Join(result.Logs, "\n")
	awaken := strings.Index(joined, "Turn 2: Greed awakens. The monster gains +20% damage each time it loses 10% max HP.")
	empower := strings.Index(joined, "Turn 2: Greed empowers the monster (+20% damage, total +20%).")
	if awaken < 0 || empower < awaken {
		t.Fatalf("early monster Greed stacks were not logged with the awakening: %s", joined)
	}
	if strings.Contains(joined, "Turn 1: Greed empowers the monster") {
		t.Fatalf("monster Greed was logged before it awakened: %s", joined)
	}
}

func TestGreedThresholdsUseIntegerTenPercentBlocks(t *testing.T) {
	got := greedThresholds(455, 275)
	if got != 4 {
		t.Fatalf("greed thresholds = %d, want 4", got)
	}
	got = greedThresholds(455, 274)
	if got != 4 {
		t.Fatalf("greed thresholds = %d, want 4", got)
	}
	got = greedThresholds(455, 273)
	if got != 4 {
		t.Fatalf("greed thresholds = %d, want 4", got)
	}
}

func TestPlayerGreedUsesExactHPPercentage(t *testing.T) {
	combat := NewCombat([]Fighter{{Stats: Stats{HP: 2185, Greed: 15}}}, Monster{}, nil)
	for _, test := range []struct {
		hp     float64
		stacks int
	}{
		{658, 6},
		{657, 6},
		{656, 6},
		{655, 7},
		{223, 8},
		{219, 8},
		{218, 9},
	} {
		combat.Players[0].HP = test.hp
		combat.updatePlayerGreed(0, 1)
		if combat.Players[0].GreedStacks != test.stacks {
			t.Fatalf("HP %v: Greed stacks = %d, want %d", test.hp, combat.Players[0].GreedStacks, test.stacks)
		}
	}
}

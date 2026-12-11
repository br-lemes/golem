package group

import (
	"math/rand"
	"reflect"
	"strings"
	"testing"
)

func TestCombatRunPartyDefeatsMonster(t *testing.T) {
	fighters := []Fighter{
		{Name: "one", Stats: Stats{HP: 100, Initiative: 100, AttackEarth: 60}},
		{Name: "two", Stats: Stats{HP: 100, Initiative: 90, AttackEarth: 60}},
	}
	monster := Monster{
		Name:  "monster",
		Stats: Stats{HP: 100},
		HP:    100,
		MaxHP: 100,
	}
	combat := NewCombat(fighters, monster, func() float64 { return 0.5 })
	result := combat.Run(10)
	if !result.Win || result.Turns != 2 {
		t.Fatalf("result = %+v, want one turn per character", result)
	}
	if len(result.FinalHP) != 2 {
		t.Fatalf("final HP = %v, want one result per player", result.FinalHP)
	}
}

func TestBurnAmountIncludesDamageBonuses(t *testing.T) {
	stats := Stats{AttackFire: 20, Dmg: 50, Burn: 20}
	got := burnAmount(stats, stats.Burn)
	if got != 6 {
		t.Fatalf("burn amount = %v, want 6", got)
	}
}

func TestBurnAmountRoundsEachElement(t *testing.T) {
	tests := []struct {
		name    string
		stats   Stats
		percent int
		want    float64
	}{
		{"imp", Stats{AttackEarth: 45}, 15, 7},
		{"death knight sword", Stats{AttackFire: 37, AttackEarth: 37}, 20, 14},
		{"perfect bow", Stats{AttackFire: 53, AttackWater: 15}, 20, 14},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := burnAmount(test.stats, test.percent)
			if got != test.want {
				t.Fatalf("burn = %v, want %v", got, test.want)
			}
		})
	}
}

func TestPartyBurnStacksAndBarrierAbsorbsTick(t *testing.T) {
	fighters := []Fighter{
		{Stats: Stats{HP: 100, AttackFire: 53, AttackWater: 15, Burn: 20}},
		{Stats: Stats{HP: 100, AttackWater: 75, Burn: 20}},
		{Stats: Stats{HP: 100}},
	}
	monster := Monster{Stats: Stats{HP: 1000}, HP: 1000, MaxHP: 1000}
	combat := NewCombat(fighters, monster, func() float64 { return 0.99 })
	first := strings.Join(combat.preparePlayerAction(0, 3), "\n")
	second := strings.Join(combat.preparePlayerAction(1, 4), "\n")
	if !strings.Contains(first, "Turn 1: Character_1 applies a burn of 14") {
		t.Fatalf("first burn application missing: %s", first)
	}
	if !strings.Contains(second, "burn of 15 on the monster. (Monster burn: 29)") {
		t.Fatalf("second burn was not added: %s", second)
	}
	combat.Monster.Barrier = 10
	logs := strings.Join(combat.attackMonster(2, 5), "\n")
	if !strings.Contains(logs, "barrier absorbs 10 burn damage") {
		t.Fatalf("burn was not absorbed by barrier: %s", logs)
	}
	if !strings.Contains(logs, "Monster suffers 19 burn damage") {
		t.Fatalf("burn was not absorbed by barrier: %s", logs)
	}
	if combat.Monster.HP != 981 {
		t.Fatalf("monster HP = %v, want 981", combat.Monster.HP)
	}
}

func TestMonsterDefeatedByBurnCannotAttack(t *testing.T) {
	fighter := Fighter{Stats: Stats{HP: 2055, AttackWater: 510, Initiative: 10}}
	monster := Monster{
		Name:  "Spider",
		Stats: Stats{HP: 550, AttackFire: 33, AttackWater: 27, Poison: 20},
		HP:    550,
		MaxHP: 550,
	}
	combat := NewCombat([]Fighter{fighter}, monster, func() float64 { return 0.99 })
	combat.Monster.BurnDamage = 78
	result := combat.Run(100)
	logs := strings.Join(result.Logs, "\n")
	if !result.Win || result.Turns != 2 || result.FinalHP[0] != 2055 {
		t.Fatalf("unexpected fight result: %+v", result)
	}
	if !strings.Contains(logs, "Turn 2: Monster has been defeated!") {
		t.Fatalf("missing defeat log: %s", logs)
	}
	if strings.Contains(logs, "applies a poison") || strings.Contains(logs, "Spider used") {
		t.Fatalf("defeated monster acted: %s", logs)
	}
}

func TestMonsterBurnRoundsInitialDamage(t *testing.T) {
	fighter := Fighter{Stats: Stats{HP: 100}}
	monster := Monster{
		Stats: Stats{HP: 1000, AttackEarth: 45, Burn: 15},
		HP:    1000,
		MaxHP: 1000,
	}
	combat := NewCombat([]Fighter{fighter}, monster, func() float64 { return 0.99 })
	logs := strings.Join(combat.attackMonster(0, 1), "\n")
	if combat.Players[0].BurnDamage != 7 {
		t.Fatalf("initial burn = %v, want 7", combat.Players[0].BurnDamage)
	}
	if !strings.Contains(logs, "applies a burn of 7") {
		t.Fatalf("initial burn log missing: %s", logs)
	}
}

func TestBurnDecayMatchesObservedAPISequences(t *testing.T) {
	sequences := [][]int{
		{7, 6, 5, 4, 3, 2, 1, 0},
		{15, 13, 12, 11, 10, 9, 8, 7, 6, 5, 4, 3, 2, 1, 0},
		{25, 23, 21, 19, 17},
		{35, 31},
		{45, 41, 37, 33, 30},
		{55, 49, 44, 40},
		{40, 36, 32, 29, 26, 23, 21, 19, 17, 15, 13},
	}
	for _, sequence := range sequences {
		for i := 1; i < len(sequence); i++ {
			got := int(decayBurnDamage(sequence[i-1]))
			if got != sequence[i] {
				t.Errorf("burn decay %d = %d, want %d", sequence[i-1], got, sequence[i])
			}
		}
	}
}

func TestBerserkerActivationLoggedOnMonsterTurn(t *testing.T) {
	fighter := Fighter{Stats: Stats{HP: 100, AttackFire: 80}}
	monster := Monster{
		Stats:         Stats{HP: 100},
		HP:            100,
		MaxHP:         100,
		BerserkerRage: 30,
	}
	combat := NewCombat([]Fighter{fighter}, monster, func() float64 { return 0.99 })
	playerLogs := strings.Join(combat.attackPlayer(0, 1), "\n")
	if strings.Contains(playerLogs, "Berserker Rage activates") {
		t.Fatal("Berserker activation logged during player attack")
	}
	monsterLogs := strings.Join(combat.attackMonster(0, 2), "\n")
	if !strings.Contains(monsterLogs, "Turn 2: The monster's Berserker Rage activates") {
		t.Fatalf("Berserker activation missing from monster turn: %s", monsterLogs)
	}
}

func TestVoidDrainUsesCurrentHPOfLivingParty(t *testing.T) {
	fighters := []Fighter{
		{Stats: Stats{HP: 1410}},
		{Stats: Stats{HP: 1410}},
		{Stats: Stats{HP: 1410}},
	}
	monster := Monster{
		Stats:     Stats{HP: 1000},
		HP:        500,
		MaxHP:     1000,
		VoidDrain: 10,
	}
	combat := NewCombat(fighters, monster, func() float64 { return 0.99 })
	combat.Monster.Turns = 3
	combat.Players[0].HP = 375
	combat.Players[1].HP = 521
	combat.Players[2].HP = 0
	combat.Players[2].Alive = false
	combat.attackMonster(0, 4)
	if combat.Players[0].HP != 338 || combat.Players[1].HP != 469 {
		t.Fatalf("party HP = %v, %v; want 338, 469", combat.Players[0].HP, combat.Players[1].HP)
	}
	if combat.Monster.HP != 589 {
		t.Fatalf("monster HP = %v, want 589", combat.Monster.HP)
	}
}

func TestMonsterLifestealCombinesHitsAndRounds(t *testing.T) {
	for _, test := range []struct {
		name     string
		fire     int
		hp       float64
		wantHeal int
	}{
		{name: "half rounded up with fatal hit", fire: 17, hp: 100, wantHeal: 9},
		{name: "fraction rounded up", fire: 18, hp: 100, wantHeal: 9},
		{name: "capped at max HP", fire: 17, hp: 997, wantHeal: 3},
	} {
		t.Run(test.name, func(t *testing.T) {
			fighter := Fighter{Stats: Stats{HP: 34}}
			monster := Monster{
				Name: "Vampire",
				Stats: Stats{
					HP:         1000,
					AttackFire: test.fire,
					AttackAir:  39,
					Lifesteal:  10,
				},
				HP:    test.hp,
				MaxHP: 1000,
			}
			combat := NewCombat([]Fighter{fighter}, monster, func() float64 { return 0.99 })
			combat.CriticalDecisions = []CriticalDecision{{
				Actor:    -1,
				Critical: true,
			}}
			logs := strings.Join(combat.attackMonster(0, 1), "\n")
			if combat.Monster.HP != test.hp+float64(test.wantHeal) {
				t.Fatalf("monster HP = %v, want %v", combat.Monster.HP, test.hp+float64(test.wantHeal))
			}
			if strings.Count(logs, "from lifesteal") != 1 {
				t.Fatalf("expected one lifesteal event: %s", logs)
			}
			if combat.Players[0].Alive {
				t.Fatalf("expected fatal attack: %s", logs)
			}
		})
	}
}

func TestLifestealCombinesElementalHits(t *testing.T) {
	fighter := Fighter{
		Stats: Stats{
			HP:             1000,
			AttackFire:     10,
			AttackWater:    10,
			CriticalStrike: 100,
			Lifesteal:      25,
		},
	}
	monster := Monster{Stats: Stats{HP: 1000}, HP: 1000, MaxHP: 1000}
	combat := NewCombat([]Fighter{fighter}, monster, func() float64 { return 0 })
	combat.Players[0].HP = 500
	logs := strings.Join(combat.attackPlayer(0, 1), "\n")
	if combat.Players[0].HP != 508 {
		t.Fatalf("HP = %v, want 508", combat.Players[0].HP)
	}
	if strings.Count(logs, "from lifesteal") != 1 {
		t.Fatalf("expected one lifesteal event: %s", logs)
	}
}

func TestMonsterMirrorStopsAttackWhenAttackerIsDefeated(t *testing.T) {
	fighter := Fighter{
		Stats: Stats{
			HP:             100,
			AttackFire:     100,
			AttackWater:    100,
			CriticalStrike: 100,
			Lifesteal:      25,
			Frenzy:         15,
		},
	}
	monster := Monster{
		Name:  "Pixie",
		Stats: Stats{HP: 1000, EnchantedMirror: 50},
		HP:    1000,
		MaxHP: 1000,
	}
	combat := NewCombat([]Fighter{fighter}, monster, func() float64 { return 0 })
	combat.Players[0].HP = 50
	logs := strings.Join(combat.attackPlayer(0, 2), "\n")
	if combat.Players[0].Alive || combat.Players[0].HP != 0 {
		t.Fatal("reflected damage did not defeat the attacker")
	}
	if combat.Monster.HP != 850 || strings.Contains(logs, "water attack") {
		t.Fatalf("attack continued after defeat: %s", logs)
	}
	if strings.Contains(logs, "from lifesteal") || !strings.Contains(logs, "Frenzy triggers on critical") {
		t.Fatalf("incorrect effects after reflection: %s", logs)
	}
}

func TestMonsterMirrorCooldownUsesMonsterTurns(t *testing.T) {
	fighter := Fighter{Stats: Stats{HP: 1000, AttackFire: 10}}
	monster := Monster{
		Name:  "Pixie",
		Stats: Stats{HP: 1000, EnchantedMirror: 50},
		HP:    1000,
		MaxHP: 1000,
	}
	combat := NewCombat([]Fighter{fighter}, monster, func() float64 { return 0.99 })
	for _, step := range []struct {
		monsterTurns int
		wantMirror   bool
	}{
		{1, true},
		{1, false},
		{3, false},
		{4, true},
	} {
		combat.Monster.Turns = step.monsterTurns
		logs := strings.Join(combat.attackPlayer(0, 1), "\n")
		if strings.Contains(logs, "Enchanted Mirror activates") != step.wantMirror {
			t.Fatalf("monster turns %d: unexpected mirror logs: %s", step.monsterTurns, logs)
		}
	}
}

func TestLifestealExcludesBarrierAbsorption(t *testing.T) {
	fighter := Fighter{
		Stats: Stats{
			HP:             1000,
			AttackFire:     10,
			AttackWater:    10,
			CriticalStrike: 100,
			Lifesteal:      25,
		},
	}
	monster := Monster{
		Stats:   Stats{HP: 1000},
		HP:      1000,
		MaxHP:   1000,
		Barrier: 10,
	}
	combat := NewCombat([]Fighter{fighter}, monster, func() float64 { return 0 })
	combat.Players[0].HP = 500
	combat.attackPlayer(0, 1)
	if combat.Players[0].HP != 505 {
		t.Fatalf("HP = %v, want 505 after barrier absorption", combat.Players[0].HP)
	}
}

func TestElementalDamageWithTemporaryEffects(t *testing.T) {
	tests := []struct {
		name                                     string
		attack, bonus, resistance, greed, frenzy int
		want                                     int
	}{
		{"sand snake frenzy", 115, 195, 0, 0, 15, 356},
		{"lich frenzy", 85, 129, 24, 0, 15, 158},
		{"lich greed", 8, 129, 24, 15, 0, 14},
		{"lich greed stacks", 5, 129, 24, 45, 0, 10},
		{"lich greed and frenzy", 12, 139, 18, 45, 12, 29},
		{"fennec greed", 115, 218, -20, 30, 0, 481},
		{"duskworm resistance", 550, 0, 55, 0, 0, 248},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			got := elemental(test.attack, test.bonus, test.resistance, test.greed, test.frenzy)
			if got != test.want {
				t.Fatalf("damage = %d, want %d", got, test.want)
			}
		})
	}
}

func TestPoisonAntidoteTicksAndDoesNotReapply(t *testing.T) {
	combat := NewCombat([]Fighter{{
		Stats:     Stats{HP: 100, Initiative: 1, AttackEarth: 1},
		Utilities: []Utility{{Code: "antidote", Antipoison: 50, Quantity: 2}},
	}}, Monster{
		Stats: Stats{HP: 1000, Initiative: 10, Poison: 100},
		HP:    1000,
		MaxHP: 1000,
		Name:  "snake",
	}, func() float64 { return 0.99 })
	result := combat.Run(10)
	joined := strings.Join(result.Logs, "\n")
	if strings.Count(joined, "The monster applies a poison") != 1 {
		t.Fatalf("poison applications = %d, want 1", strings.Count(joined, "The monster applies a poison"))
	}
	application := strings.Index(joined, "The monster applies a poison")
	tick := strings.Index(joined, "suffers from poison")
	if application < 0 || tick < 0 || application > tick {
		t.Fatal("poison was not applied before its first tick")
	}
	if !strings.Contains(joined, "suffers from poison and loses 50 HP") {
		t.Fatal("remaining poison did not tick after antidote")
	}
}

func TestCombatRunMonsterDefeatsParty(t *testing.T) {
	fighters := []Fighter{{Name: "one", Stats: Stats{HP: 10, Initiative: 10}}}
	monster := Monster{
		Name:  "monster",
		Stats: Stats{AttackFire: 20, Initiative: 100},
		HP:    100,
		MaxHP: 100,
	}
	combat := NewCombat(fighters, monster, func() float64 { return 0.5 })
	result := combat.Run(10)
	if result.Win || result.FinalHP[0] != 0 {
		t.Fatalf("result = %+v, want party loss", result)
	}
}

func TestCombatRunRaidSurvivalIsWin(t *testing.T) {
	fighters := []Fighter{{Name: "one", Stats: Stats{HP: 100, Initiative: 100}}}
	monster := Monster{
		Name:  "raid",
		Type:  "raid_boss",
		Stats: Stats{Initiative: 90},
		HP:    1000,
		MaxHP: 1000,
	}
	combat := NewCombat(fighters, monster, func() float64 { return 0.5 })
	result := combat.Run(2)
	if !result.Win || result.Turns != 2 || result.FinalHP[0] <= 0 {
		t.Fatalf("result = %+v, want raid survival win", result)
	}
}

func TestCombatRunNormalSurvivalIsLoss(t *testing.T) {
	fighters := []Fighter{{Name: "one", Stats: Stats{HP: 100, Initiative: 100}}}
	monster := Monster{
		Name:  "boss",
		Type:  "boss",
		Stats: Stats{Initiative: 90},
		HP:    1000,
		MaxHP: 1000,
	}
	combat := NewCombat(fighters, monster, func() float64 { return 0.5 })
	result := combat.Run(2)
	if result.Win || result.Turns != 2 || result.FinalHP[0] <= 0 {
		t.Fatalf("result = %+v, want normal survival loss", result)
	}
}

func TestNewCombatCopiesUtilities(t *testing.T) {
	fighters := []Fighter{{
		Name:      "one",
		Stats:     Stats{HP: 100, Initiative: 10},
		Utilities: []Utility{{Code: "health_potion", Restore: 50, Quantity: 1}},
	}}
	monster := Monster{
		Name:  "monster",
		Stats: Stats{AttackFire: 60, Initiative: 100},
		HP:    100,
		MaxHP: 100,
	}

	first := NewCombat(fighters, monster, func() float64 { return 0.5 })
	first.Run(2)
	if first.Players[0].Fighter.Utilities[0].Quantity != 0 {
		t.Fatalf("first combat utility quantity = %d, want 0", first.Players[0].Fighter.Utilities[0].Quantity)
	}
	if fighters[0].Utilities[0].Quantity != 1 {
		t.Fatalf("fighter utility quantity = %d, want 1", fighters[0].Utilities[0].Quantity)
	}

	second := NewCombat(fighters, monster, func() float64 { return 0.5 })
	if second.Players[0].Fighter.Utilities[0].Quantity != 1 {
		t.Fatalf("second combat utility quantity = %d, want 1", second.Players[0].Fighter.Utilities[0].Quantity)
	}
}

func TestSimulateManyUsesInjectedRNG(t *testing.T) {
	fighters := []Fighter{{
		Name: "one",
		Stats: Stats{
			HP:             100,
			Initiative:     100,
			AttackFire:     30,
			CriticalStrike: 50,
		},
	}}
	monster := Monster{
		Name: "monster",
		Stats: Stats{
			HP:             100,
			Initiative:     90,
			AttackFire:     10,
			CriticalStrike: 50,
		},
		HP:    100,
		MaxHP: 100,
	}
	first := SimulateMany(fighters, monster, SimulationOptions{
		Iterations: 5,
		RNG:        rand.New(rand.NewSource(1)).Float64,
	})
	second := SimulateMany(fighters, monster, SimulationOptions{
		Iterations: 5,
		RNG:        rand.New(rand.NewSource(1)).Float64,
	})
	if !reflect.DeepEqual(first, second) {
		t.Fatal("simulations with the same RNG seed differ")
	}
}

func TestAntidoteLogUsesItemNameAndRemainingPoison(t *testing.T) {
	fighter := Fighter{
		Stats: Stats{HP: 100},
		Utilities: []Utility{{
			Code:       "small_antidote",
			Antipoison: 20,
			Quantity:   1,
		}},
	}
	combat := NewCombat([]Fighter{fighter}, Monster{}, nil)
	combat.Players[0].Poison = 100
	logs := combat.applyPoison(0, 3)
	want := "Turn 3: Character_1 used Small Antidote and removed 20 poison. (Character poison: 80)"
	if len(logs) == 0 || logs[0] != want {
		t.Fatalf("poison logs = %v, want %q", logs, want)
	}
}

func TestMonsterFrenzyLogsCriticalTriggerOnce(t *testing.T) {
	fighter := Fighter{Stats: Stats{HP: 10}}
	monster := Monster{
		Stats: Stats{HP: 1000, AttackFire: 10, AttackWater: 10, Frenzy: 60},
		HP:    1000,
		MaxHP: 1000,
	}
	combat := NewCombat([]Fighter{fighter}, monster, func() float64 { return 0.99 })
	combat.CriticalDecisions = []CriticalDecision{{Actor: -1, Critical: true}}
	logs := strings.Join(combat.attackMonster(0, 1), "\n")
	if strings.Count(logs, "The monster's Frenzy triggers on critical") != 1 {
		t.Fatalf("expected one Frenzy trigger: %s", logs)
	}
}

func TestPlayerFrenzyRefreshesInsteadOfStacking(t *testing.T) {
	fighter := Fighter{Stats: Stats{HP: 100, AttackFire: 100, Frenzy: 15}}
	monster := Monster{Stats: Stats{HP: 10000}, HP: 10000, MaxHP: 10000}
	combat := NewCombat([]Fighter{fighter}, monster, func() float64 { return 0.99 })
	combat.CriticalDecisions = []CriticalDecision{
		{Actor: 0, Critical: true},
		{Actor: 0, Critical: true},
	}

	combat.attackPlayer(0, 1)
	combat.attackPlayer(0, 2)
	if combat.Players[0].FrenzyBonus != 15 {
		t.Fatalf("Frenzy bonus = %d, want 15 after repeated criticals", combat.Players[0].FrenzyBonus)
	}
}

func TestPlayerFrenzyLatestSourceReplacesPreviousBonus(t *testing.T) {
	fighters := []Fighter{
		{
			Stats: Stats{
				HP:             100,
				AttackFire:     100,
				Frenzy:         15,
				CriticalStrike: 100,
			},
		},
		{
			Stats: Stats{
				HP:             100,
				AttackFire:     100,
				Frenzy:         12,
				CriticalStrike: 100,
			},
		},
		{
			Stats: Stats{HP: 100, AttackFire: 100},
		},
	}
	monster := Monster{Stats: Stats{HP: 10000}, HP: 10000, MaxHP: 10000}
	combat := NewCombat(fighters, monster, func() float64 { return 0 })

	for _, step := range []struct {
		actor, turn, want int
	}{
		{0, 1, 15},
		{1, 2, 12},
		{0, 3, 15},
	} {
		combat.attackPlayer(step.actor, step.turn)
		for index, player := range combat.Players {
			if player.FrenzyBonus != step.want {
				t.Fatalf("turn %d character %d Frenzy = %d, want %d", step.turn, index+1, player.FrenzyBonus, step.want)
			}
		}
	}
}

func TestFrenzyDoesNotPersistAfterNextAttackWithDefeatedAllies(t *testing.T) {
	fighters := []Fighter{
		{Stats: Stats{HP: 100, AttackFire: 100, Frenzy: 15}},
		{Stats: Stats{HP: 100}},
		{Stats: Stats{HP: 100}},
	}
	monster := Monster{Stats: Stats{HP: 10000}, HP: 10000, MaxHP: 10000}
	combat := NewCombat(fighters, monster, func() float64 { return 0.99 })
	combat.CriticalDecisions = []CriticalDecision{
		{Actor: 0, Critical: true},
		{Actor: 0, Critical: false},
		{Actor: 0, Critical: false},
	}
	combat.Players[1].Alive = false
	combat.Players[2].Alive = false
	combat.attackPlayer(0, 82)
	next := strings.Join(combat.attackPlayer(0, 84), "\n")
	later := strings.Join(combat.attackPlayer(0, 86), "\n")
	if !strings.Contains(next, "dealt 115 damage") || !strings.Contains(later, "dealt 100 damage") {
		t.Fatalf("Frenzy should affect only the next attack: %s / %s", next, later)
	}
}

func TestRestorePotionRequiresLessThanHalfHP(t *testing.T) {
	for _, test := range []struct {
		hp       float64
		consumed bool
	}{
		{hp: 49, consumed: true},
		{hp: 50, consumed: false},
		{hp: 51, consumed: false},
	} {
		fighter := Fighter{
			Stats: Stats{HP: 100},
			Utilities: []Utility{{
				Code:     "health_potion",
				Restore:  50,
				Quantity: 1,
			}},
		}
		combat := NewCombat([]Fighter{fighter}, Monster{}, nil)
		combat.Players[0].HP = test.hp
		log := combat.consumeRestore(0, 1)
		if (log != "") != test.consumed {
			t.Fatalf("HP %v: potion consumed = %t, want %t", test.hp, log != "", test.consumed)
		}
	}
}

func TestMetrics(t *testing.T) {
	metrics := Metrics([]Result{
		{Turns: 3, FinalHP: []float64{20, 30}},
		{Turns: 5, FinalHP: []float64{0, 10}},
	})
	if metrics.AverageTurns != 4 {
		t.Fatalf("average turns = %v, want 4", metrics.AverageTurns)
	}
	if metrics.AverageFinalHP != 30 {
		t.Fatalf("average final HP = %v, want 30", metrics.AverageFinalHP)
	}
}

func TestDefeatedCharacterKeepsItsScheduledTurn(t *testing.T) {
	fighters := []Fighter{
		{
			Name:  "survivor",
			Stats: Stats{HP: 100, AttackEarth: 1, Initiative: 200},
		},
		{
			Name:  "victim",
			Stats: Stats{HP: 10, Initiative: 150},
		},
	}
	monster := Monster{
		Name:  "wolf",
		Stats: Stats{HP: 1000, AttackFire: 100, Initiative: 100},
		HP:    1000,
		MaxHP: 1000,
	}
	combat := NewCombat(fighters, monster, func() float64 { return 0.99 })
	result := combat.Run(6)
	joined := strings.Join(result.Logs, "\n")
	if !strings.Contains(joined, "Turn 6: wolf used fire attack") {
		t.Fatalf("monster did not preserve the defeated slot: %s", joined)
	}
	if strings.Contains(joined, "Turn 5: wolf used fire attack") {
		t.Fatalf("monster acted during the defeated character's slot: %s", joined)
	}
}

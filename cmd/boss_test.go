package cmd

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/br-lemes/golem/pkg/best/combat"
	"github.com/br-lemes/golem/pkg/parser"
	"github.com/br-lemes/golem/pkg/routine"
	"github.com/br-lemes/golem/pkg/schemas"
	"github.com/br-lemes/golem/pkg/utils"
	"github.com/spf13/cobra"
)

func TestBossUseCompletion(t *testing.T) {
	for _, name := range []string{"use", "use1", "use2", "use3"} {
		complete, found := bossCmd.GetFlagCompletionFunc(name)
		if !found {
			t.Fatalf("missing completion for --%s", name)
		}
		suggestions, _ := complete(bossCmd, nil, "iron_ring,")
		if !slices.Contains(suggestions, "iron_ring,iron_ring") {
			t.Fatalf("--%s suggestions do not include repeated ring", name)
		}
		for _, suggestion := range suggestions {
			if strings.Contains(suggestion, "@") {
				t.Fatalf("--%s suggests a slot: %s", name, suggestion)
			}
		}
	}
}

func TestBossPrepareMembersDoesNotWaitForOtherEquipment(t *testing.T) {
	blocked := make(chan struct{})
	started := make(chan struct{})
	prepared := make(chan struct{})
	done := make(chan error, 1)
	members := []schemas.CharacterSchema{{Name: "one"}, {Name: "two"}}
	go func() {
		done <- bossPrepareMembers(members, func(i int) (schemas.CharacterSchema, error) {
			if i == 1 {
				close(started)
				<-blocked
			}
			return members[i], nil
		}, func(i int, character schemas.CharacterSchema) error {
			if i == 0 && character.Name == "one" {
				close(prepared)
			}
			return nil
		})
	}()
	<-started
	select {
	case <-prepared:
	case <-time.After(2 * time.Second):
		close(blocked)
		t.Fatal("first member waited for the second member to equip")
	}
	select {
	case err := <-done:
		t.Fatalf("returned before second member finished: %v", err)
	default:
	}
	close(blocked)
	err := <-done
	if err != nil {
		t.Fatal(err)
	}
}

func TestBossPrepareMembersReturnsEquipmentError(t *testing.T) {
	want := errors.New("equip failed")
	err := bossPrepareMembers([]schemas.CharacterSchema{{Name: "one"}}, func(int) (schemas.CharacterSchema, error) {
		return schemas.CharacterSchema{}, want
	}, func(int, schemas.CharacterSchema) error {
		t.Error("preparation must not run after an equipment error")
		return nil
	})
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want %v", err, want)
	}
}

func TestBossPrepareMembersWithoutEquipment(t *testing.T) {
	members := []schemas.CharacterSchema{{Name: "one"}, {Name: "two"}}
	prepared := make(chan string, len(members))
	err := bossPrepareMembers(members, nil, func(_ int, character schemas.CharacterSchema) error {
		prepared <- character.Name
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	close(prepared)
	names := map[string]bool{}
	for name := range prepared {
		names[name] = true
	}
	if !names["one"] || !names["two"] {
		t.Fatalf("prepared = %v", names)
	}
}

func TestBossNoEquipFlag(t *testing.T) {
	command := &cobra.Command{}
	err := utils.RegisterFlags[fightFlags](command)
	if err != nil {
		t.Fatal(err)
	}
	flags, err := utils.ReadFlags[fightFlags](command)
	if err != nil || flags.NoEquip {
		t.Fatalf("default flags = %+v, error = %v", flags, err)
	}
	err = command.Flags().Set("no-equip", "true")
	if err != nil {
		t.Fatal(err)
	}
	flags, err = utils.ReadFlags[fightFlags](command)
	if err != nil || !flags.NoEquip {
		t.Fatalf("flags = %+v, error = %v", flags, err)
	}
}

func TestBossWithoutFlag(t *testing.T) {
	command := &cobra.Command{}
	err := utils.RegisterFlags[fightFlags](command)
	if err != nil {
		t.Fatal(err)
	}
	err = command.Flags().Set("without", "iron_sword")
	if err != nil {
		t.Fatal(err)
	}
	flags, err := utils.ReadFlags[fightFlags](command)
	if err != nil {
		t.Fatal(err)
	}
	if len(flags.Without) != 1 || flags.Without[0] != "iron_sword" {
		t.Fatalf("without = %v", flags.Without)
	}
	_, err = bossValidateUses(flags, bossTargetFlags{}, 2)
	if err != nil {
		t.Fatal(err)
	}
	flags.NoEquip = true
	err = fightValidate("cow", flags, false)
	if err == nil || !strings.Contains(err.Error(), "--no-equip") {
		t.Fatalf("expected no-equip conflict, got %v", err)
	}
	_, err = bossValidateUses(fightFlags{Without: []string{"missing_item"}}, bossTargetFlags{}, 2)
	if err == nil {
		t.Fatal("expected an error for an unknown item")
	}
}

func TestBossUseCombatSyntax(t *testing.T) {
	flags := fightFlags{Use: []string{"mithril_ring=2"}}
	targets := bossTargetFlags{Use2: []string{"life_crystal"}}
	items, err := bossValidateUses(flags, targets, 2)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 2 || items[0].Code != "mithril_ring" || items[0].Slot != nil || *items[0].Quantity != 2 || items[1].Code != "life_crystal" || items[1].Slot != nil {
		t.Fatalf("items = %+v", items)
	}
	_, err = bossValidateUses(fightFlags{Use: []string{"mithril_ring@1"}}, bossTargetFlags{}, 2)
	if err == nil {
		t.Fatal("expected explicit slot to be rejected")
	}
	err = bossValidateOwnedItems(items, map[string]int{
		"mithril_ring": 2,
		"life_crystal": 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	err = bossValidateOwnedItems(items, map[string]int{
		"mithril_ring": 1,
		"life_crystal": 1,
	})
	if err == nil || !strings.Contains(err.Error(), "stock exceeds") {
		t.Fatalf("expected unavailable stock error, got %v", err)
	}
	err = bossValidateOwnedItems(parser.ItemList{{Code: "iron_sword"}}, nil)
	if err == nil || !strings.Contains(err.Error(), "not available") {
		t.Fatalf("expected missing item error, got %v", err)
	}
	_, err = bossValidateUses(fightFlags{}, bossTargetFlags{
		Use3: []string{"iron_sword"},
	}, 2)
	if err == nil || !strings.Contains(err.Error(), "--use3") {
		t.Fatalf("expected missing member error, got %v", err)
	}
	_, err = bossValidateUses(fightFlags{NoEquip: true}, bossTargetFlags{
		Use1: []string{"iron_sword"},
	}, 2)
	if err == nil || !strings.Contains(err.Error(), "--no-equip") {
		t.Fatalf("expected no-equip conflict, got %v", err)
	}
	_, err = bossValidateUses(fightFlags{
		Use:     []string{"mithril_ring"},
		Without: []string{"mithril_ring"},
	}, bossTargetFlags{}, 2)
	if err == nil {
		t.Fatal("expected conflict for forbidden forced item")
	}
}

func TestBossApplyCombatResult(t *testing.T) {
	result := combat.TeamResult{
		Winrate: 98,
		Characters: []combat.TeamMember{
			{Equipment: map[string]string{"utility1": "health_potion"}},
			{Equipment: map[string]string{"utility2": "fire_res_potion"}},
		},
	}
	options := make([]fightOptions, 2)
	err := bossApplyCombatResult(result, options, fightFlags{})
	if err == nil || !strings.Contains(err.Error(), "winrate") {
		t.Fatalf("expected unsafe error, got %v", err)
	}
	flags := fightFlags{AllowUnsafe: true}
	err = bossApplyCombatResult(result, options, flags)
	if err == nil || !strings.Contains(err.Error(), "--use-utilities") {
		t.Fatalf("expected utilities error, got %v", err)
	}
	flags.UseUtilities = true
	flags.Utility1 = []string{"health_potion"}
	err = bossApplyCombatResult(result, options, flags)
	if err == nil || !strings.Contains(err.Error(), "cannot override") {
		t.Fatalf("expected override error, got %v", err)
	}
	flags.Utility1 = nil
	err = bossApplyCombatResult(result, options, flags)
	if err != nil {
		t.Fatal(err)
	}
	if options[0].Utility1 != "health_potion" || options[1].Utility2 != "fire_res_potion" {
		t.Fatalf("incorrect utility assignment: %+v", options)
	}
}

func TestBossApplyPlannedUtilitiesPreservesReserves(t *testing.T) {
	options := []fightOptions{
		{
			Utility1:        "diabolic_elixir",
			Utility2:        "health_potion",
			Utility1Reserve: 10,
			Utility2Reserve: 20,
			Utility1Limit:   37,
			Utility2Limit:   38,
			Utility1Minimum: 3,
			Utility2Minimum: 1,
		},
		{
			Utility1:        "health_potion",
			Utility1Reserve: 30,
			Utility2Reserve: 5,
		},
		{
			Utility1:        "diabolic_elixir",
			Utility1Reserve: 15,
			Utility2Reserve: 5,
		},
	}
	equipment := []routine.TeamEquipment{
		{
			Equipment: map[string]string{
				"utility1": "health_potion",
				"utility2": "diabolic_elixir",
			},
		},
		{
			Equipment: map[string]string{
				"utility1": "health_potion",
				"utility2": "",
			},
		},
		{
			Equipment: map[string]string{
				"utility1": "",
				"utility2": "diabolic_elixir",
			},
		},
	}
	bossApplyPlannedUtilities(options, equipment)
	if options[0].Utility1 != "health_potion" || options[0].Utility2 != "diabolic_elixir" {
		t.Fatalf("utilities were not updated: %+v", options[0])
	}
	if options[0].Utility1Reserve != 20 || options[0].Utility2Reserve != 10 {
		t.Fatalf("reserves were not moved with utilities: %+v", options[0])
	}
	if options[0].Utility1Limit != 38 || options[0].Utility2Limit != 37 || options[0].Utility1Minimum != 1 || options[0].Utility2Minimum != 3 {
		t.Fatalf("limits and minimums were not moved with utilities: %+v", options[0])
	}
	if options[1].Utility1Reserve != 30 || options[1].Utility2Reserve != 5 {
		t.Fatalf("unchanged utilities changed reserves: %+v", options[1])
	}
	if options[2].Utility1Reserve != 5 || options[2].Utility2Reserve != 15 {
		t.Fatalf("single utility reserve was not moved: %+v", options[2])
	}
}

func TestBossApplyCombatResultWithoutUtilities(t *testing.T) {
	result := combat.TeamResult{
		Winrate:    100,
		Characters: []combat.TeamMember{{}, {}},
	}
	err := bossApplyCombatResult(result, make([]fightOptions, 2), fightFlags{
		UseUtilities: true,
	})
	if err == nil || !strings.Contains(err.Error(), "does not require") {
		t.Fatalf("expected unnecessary utilities error, got %v", err)
	}
	err = bossApplyCombatResult(result, make([]fightOptions, 1), fightFlags{})
	if err == nil || !strings.Contains(err.Error(), "number of characters") {
		t.Fatalf("expected character count error, got %v", err)
	}
}

package cmd

import (
	"strings"
	"testing"

	"github.com/br-lemes/golem/pkg/best/combat"
	"github.com/br-lemes/golem/pkg/schemas"
	"github.com/br-lemes/golem/pkg/utils"
	"github.com/spf13/cobra"
)

func TestFightApplyCombatResult(t *testing.T) {
	for _, test := range []struct {
		name      string
		result    combat.Result
		flags     fightFlags
		options   fightOptions
		wantError string
		want1     string
		want2     string
	}{
		{
			name:      "unsafe",
			result:    combat.Result{Winrate: 90},
			wantError: "cannot safely fight",
		},
		{
			name:   "unsafe allowed",
			result: combat.Result{Winrate: 90},
			flags:  fightFlags{AllowUnsafe: true},
		},
		{
			name: "utilities require permission",
			result: combat.Result{
				Winrate:   100,
				Equipment: map[string]string{"utility1": "health_potion"},
			},
			wantError: "use --use-utilities",
		},
		{
			name:      "utilities not required",
			result:    combat.Result{Winrate: 100},
			flags:     fightFlags{UseUtilities: true},
			wantError: "remove --use-utilities",
		},
		{
			name: "manual utility conflicts",
			result: combat.Result{
				Winrate:   100,
				Equipment: map[string]string{"utility1": "health_potion"},
			},
			flags:     fightFlags{UseUtilities: true},
			options:   fightOptions{Utility2: "other"},
			wantError: "cannot override",
		},
		{
			name: "selected utilities",
			result: combat.Result{
				Winrate: 100,
				Equipment: map[string]string{
					"utility1": "health_potion",
					"utility2": "diabolic_elixir",
				},
			},
			flags: fightFlags{UseUtilities: true},
			want1: "health_potion",
			want2: "diabolic_elixir",
		},
		{
			name:    "manual utility without simulated utility",
			result:  combat.Result{Winrate: 100},
			options: fightOptions{Utility1: "health_potion"},
			want1:   "health_potion",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			options := test.options
			err := fightApplyCombatResult(test.result.Winrate, test.result.Equipment, &options, test.flags, "chicken")
			if test.wantError != "" {
				if err == nil || !strings.Contains(err.Error(), test.wantError) {
					t.Fatalf("expected %q, got %v", test.wantError, err)
				}
				return
			}
			if err != nil || options.Utility1 != test.want1 || options.Utility2 != test.want2 {
				t.Fatalf("options = %+v, error = %v", options, err)
			}
		})
	}
}

func TestFightUtilityLimitValidation(t *testing.T) {
	for _, flags := range []fightFlags{
		{Utility1Limit: 0, Utility2Limit: 100},
		{Utility1Limit: 101, Utility2Limit: 100},
		{Utility1Limit: 100, Utility2Limit: 0},
		{Utility1Limit: 100, Utility2Limit: 101},
	} {
		if fightUtilityLimitsValidate(flags) == nil {
			t.Fatalf("invalid limits accepted: %+v", flags)
		}
	}
	err := fightUtilityLimitsValidate(fightFlags{
		Utility1Limit: 37,
		Utility2Limit: 38,
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestFightAnalyzeUtilitiesUsesBoostConsumption(t *testing.T) {
	characters := []schemas.CharacterSchema{{Name: "hero", Level: 40}}
	equipment := []map[string]string{{"weapon": "iron_sword"}}
	options := []fightOptions{{
		Utility1:      "health_boost_potion",
		Utility1Limit: 37,
		Utility2Limit: 100,
	}}
	monster := schemas.MonsterSchema{Code: "boost_test", Level: 1, Hp: 10}
	err := fightAnalyzeUtilities(characters, equipment, options, monster)
	if err != nil {
		t.Fatal(err)
	}
	if options[0].Utility1Minimum != 1 || options[0].Utility1Limit != 37 {
		t.Fatalf("utility policy = %+v", options[0])
	}
	_, found := equipment[0]["utility1"]
	if found {
		t.Fatal("utility analysis mutated the original equipment")
	}
}

func TestFightValidateRejectsOptimizerOptionsWithoutEquipment(t *testing.T) {
	for _, flags := range []fightFlags{
		{NoEquip: true, Use: []string{"iron_sword"}},
		{NoEquip: true, Without: []string{"iron_sword"}},
	} {
		err := fightValidate("cow", flags, false)
		if err == nil || !strings.Contains(err.Error(), "--no-equip") {
			t.Fatalf("expected no-equip conflict, got %v", err)
		}
	}
}

func TestFightEquipmentFlags(t *testing.T) {
	command := &cobra.Command{}
	err := utils.RegisterFlags[fightFlags](command)
	if err != nil {
		t.Fatalf("register fight item flags: %v", err)
	}
	err = command.Flags().Set("without", "iron_sword")
	if err != nil {
		t.Fatalf("set without flag: %v", err)
	}
	err = command.Flags().Set("use", "copper_sword")
	if err != nil {
		t.Fatalf("set use flag: %v", err)
	}
	flags, err := utils.ReadFlags[fightFlags](command)
	if err != nil {
		t.Fatalf("read fight item flags: %v", err)
	}
	if len(flags.Without) != 1 || flags.Without[0] != "iron_sword" {
		t.Fatalf("without = %v", flags.Without)
	}
	if len(flags.Use) != 1 || flags.Use[0] != "copper_sword" {
		t.Fatalf("use = %v", flags.Use)
	}
}

func TestFightUseKeepsPlainItemSyntax(t *testing.T) {
	err := fightValidateEquipment(fightFlags{Use: []string{"iron_sword@1"}}, nil)
	if err == nil {
		t.Fatal("fight should reject best combat slot syntax")
	}
}

func TestValidateFightItems(t *testing.T) {
	bank := map[string]int{"copper_dagger": 1}
	valid := fightFlags{
		Without: []string{"iron_sword"},
		Use:     []string{"copper_dagger"},
	}
	err := fightValidateEquipment(valid, bank)
	if err != nil {
		t.Fatalf("valid items rejected: %v", err)
	}
	missing := fightFlags{Without: []string{"missing_item"}}
	err = fightValidateEquipment(missing, bank)
	if err == nil {
		t.Fatal("missing item accepted")
	}
	conflict := fightFlags{
		Without: []string{"copper_dagger"},
		Use:     []string{"copper_dagger"},
	}
	err = fightValidateEquipment(conflict, bank)
	if err == nil {
		t.Fatal("conflicting item accepted")
	}
	unavailable := fightFlags{Use: []string{"iron_sword"}}
	err = fightValidateEquipment(unavailable, bank)
	if err == nil {
		t.Fatal("item missing from bank accepted")
	}
	insufficient := fightFlags{Use: []string{"copper_dagger", "copper_dagger"}}
	err = fightValidateEquipment(insufficient, bank)
	if err == nil {
		t.Fatal("insufficient bank quantity accepted")
	}
}

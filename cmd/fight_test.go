package cmd

import (
	"strings"
	"testing"

	"github.com/br-lemes/golem/pkg/utils"
	"github.com/spf13/cobra"
)

func TestFightAndBossShareEquipmentFlags(t *testing.T) {
	for _, command := range []*cobra.Command{fightCmd, bossCmd} {
		for _, name := range []string{"no-equip", "use", "without"} {
			if command.Flags().Lookup(name) == nil {
				t.Errorf("%s missing --%s", command.Name(), name)
			}
		}
	}
	for _, name := range []string{"use1", "use2", "use3"} {
		if fightCmd.Flags().Lookup(name) != nil {
			t.Errorf("fight must not have --%s", name)
		}
		if bossCmd.Flags().Lookup(name) == nil {
			t.Errorf("boss missing --%s", name)
		}
	}
	if !strings.Contains(bossCmd.Flags().Lookup("use").Usage, "item[@slot][=stock]") {
		t.Fatal("boss --use help must describe the combat syntax")
	}
	if strings.Contains(fightCmd.Flags().Lookup("use").Usage, "[@slot]") {
		t.Fatal("fight --use help must not describe the combat syntax")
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

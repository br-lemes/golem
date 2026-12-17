package completion

import (
	"slices"
	"testing"

	"github.com/spf13/cobra"
)

func TestEquipmentArgsIncludesMultiSlotSuffixes(t *testing.T) {
	args := equipmentArgs()
	if len(args) == 0 {
		t.Fatal("equipment arguments returned no values")
	}
	foundSuffix := false
	for _, arg := range args {
		if len(arg) > 2 && arg[len(arg)-2] == '@' {
			foundSuffix = true
			break
		}
	}
	if !foundSuffix {
		t.Fatal("equipment arguments contain no multi-slot suffix")
	}
	suggestions, _ := EquipmentArgs(1).Build()(nil, nil, "")
	if len(suggestions) == 0 {
		t.Fatal("equipment argument builder was not created")
	}
}

func TestEquipmentList(t *testing.T) {
	suggestions, directive := EquipmentList(nil, nil, "")
	if directive != cobra.ShellCompDirectiveNoFileComp {
		t.Fatalf("directive = %v", directive)
	}
	for _, expected := range []string{
		"iron_ring@1",
		"iron_ring@2",
		"iron_sword",
	} {
		if !slices.Contains(suggestions, expected) {
			t.Errorf("missing suggestion %s", expected)
		}
	}
	suggestions, _ = EquipmentList(nil, nil, "iron_ring@1,")
	if slices.Contains(suggestions, "iron_ring@1,iron_ring@1") {
		t.Fatal("duplicate slot suggestion")
	}
	if !slices.Contains(suggestions, "iron_ring@1,iron_ring@2") {
		t.Fatal("missing second ring slot")
	}
}

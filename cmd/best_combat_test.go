package cmd

import (
	"strings"
	"testing"

	"github.com/br-lemes/golem/pkg/account"
	"github.com/br-lemes/golem/pkg/cache"
	"github.com/br-lemes/golem/pkg/config"
	"github.com/br-lemes/golem/pkg/schemas"
	"github.com/spf13/pflag"
)

func TestBestCombatCommand(t *testing.T) {
	originalCharacters := account.Characters
	t.Cleanup(func() { account.Characters = originalCharacters })
	account.Characters = func() ([]schemas.CharacterSchema, error) {
		return []schemas.CharacterSchema{
			{Name: "one", Level: 40},
			{Name: "two", Level: 40},
		}, nil
	}
	for _, name := range []string{
		"all",
		"level",
		"level-pruning",
		"full",
		"allow-duplicate-adept-ring",
		"without",
		"with",
		"use",
		"loadout",
		"allow-unsafe",
	} {
		if bestCombatCmd.Flags().Lookup(name) == nil {
			t.Errorf("missing flag %q", name)
		}
	}
	if bestCombatCmd.Flags().Lookup("level-pruning").DefValue != "false" {
		t.Fatal("level pruning must be disabled by default")
	}
	err := bestCombatCmd.Args(bestCombatCmd, []string{"owlbear", "one"})
	if err != nil {
		t.Fatalf("solo arguments: %v", err)
	}
	err = bestCombatCmd.RunE(bestCombatCmd, []string{"owlbear", "one", "two"})
	if err == nil || !strings.Contains(err.Error(), "allows only 1 character") {
		t.Fatalf("expected solo requirement, got %v", err)
	}
	err = bestCombatCmd.RunE(bestCombatCmd, []string{"rosenblood", "one"})
	if err == nil || !strings.Contains(err.Error(), "requires at least 2 characters") {
		t.Fatalf("expected boss group requirement, got %v", err)
	}
	err = bestCombatCmd.RunE(bestCombatCmd, []string{"not_a_monster", "one"})
	if err == nil || !strings.Contains(err.Error(), "invalid monster") {
		t.Fatalf("expected invalid monster error, got %v", err)
	}
}

func TestBestCombatSimulatedLevel(t *testing.T) {
	flag := bestCombatCmd.Flags().Lookup("level")
	levels := flag.Value.(pflag.SliceValue)
	originalBank := account.BankItems
	t.Cleanup(func() {
		_ = levels.Replace(nil)
		flag.Changed = false
		account.BankItems = originalBank
	})
	err := cache.Initialize(config.Storage{Cache: t.TempDir() + "/cache.db"})
	if err != nil {
		t.Fatal(err)
	}
	account.BankItems = func() ([]schemas.SimpleItemSchema, error) {
		return []schemas.SimpleItemSchema{{Code: "mithril_sword", Quantity: 1}}, nil
	}
	err = bestCombatCmd.Flags().Set("level", "40")
	if err != nil {
		t.Fatal(err)
	}
	err = bestCombatCmd.Args(bestCombatCmd, []string{"chicken"})
	if err != nil {
		t.Fatalf("simulated character arguments: %v", err)
	}
	err = bestCombatCmd.Args(bestCombatCmd, []string{"chicken", "Alice"})
	if err == nil {
		t.Fatal("expected name and --level to be mutually exclusive")
	}
	err = bestCombatCmd.RunE(bestCombatCmd, []string{"chicken"})
	if err != nil {
		t.Fatalf("simulated character: %v", err)
	}
	err = levels.Replace([]string{"0"})
	if err != nil {
		t.Fatal(err)
	}
	err = bestCombatCmd.RunE(bestCombatCmd, []string{"chicken"})
	if err == nil {
		t.Fatal("expected invalid level error")
	}
	err = levels.Replace([]string{"40", "40"})
	if err != nil {
		t.Fatal(err)
	}
	err = bestCombatCmd.RunE(bestCombatCmd, []string{"chicken"})
	if err == nil || !strings.Contains(err.Error(), "allows only 1 character") {
		t.Fatalf("expected solo requirement, got %v", err)
	}
	characters, err := bestCombatValidate("rosenblood", nil, []int{40, 40})
	if err != nil || len(characters) != 2 {
		t.Fatalf("simulated group = %v, error = %v", characters, err)
	}
}

func TestBestCombatValidate(t *testing.T) {
	originalCharacters := account.Characters
	t.Cleanup(func() { account.Characters = originalCharacters })
	account.Characters = func() ([]schemas.CharacterSchema, error) {
		return []schemas.CharacterSchema{
			{Name: "br1", Level: 50},
			{Name: "BR1", Level: 40},
		}, nil
	}
	characters, err := bestCombatValidate("rosenblood", []string{"br1", "BR1"}, nil)
	if err != nil || len(characters) != 2 || characters[0].Level != 50 || characters[1].Level != 40 {
		t.Fatalf("characters = %v, error = %v", characters, err)
	}
	_, err = bestCombatValidate("rosenblood", []string{"br1", "Br1"}, nil)
	if err == nil || !strings.Contains(err.Error(), "not found in account") {
		t.Fatalf("expected character validation error, got %v", err)
	}
	_, err = bestCombatValidate("rosenblood", []string{"br1", "br1"}, nil)
	if err == nil || !strings.Contains(err.Error(), "duplicate character") {
		t.Fatalf("expected duplicate character error, got %v", err)
	}
	_, err = bestCombatValidate("rosenblood", nil, []int{40, 40, 40, 40})
	if err == nil || !strings.Contains(err.Error(), "at most 3") {
		t.Fatalf("expected party size error, got %v", err)
	}
}

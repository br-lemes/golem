package combat

import (
	"errors"
	"testing"

	"github.com/br-lemes/golem/pkg/account"
	"github.com/br-lemes/golem/pkg/schemas"
)

func TestPartyAvailable(t *testing.T) {
	original := account.BankItems
	t.Cleanup(func() { account.BankItems = original })
	account.BankItems = func() ([]schemas.SimpleItemSchema, error) {
		return []schemas.SimpleItemSchema{{Code: "ring", Quantity: 2}}, nil
	}
	inventory := []schemas.InventorySlotSchema{{Code: "ring", Quantity: 1}}
	characters := []schemas.CharacterSchema{
		{Ring1Slot: "ring", Inventory: &inventory},
		{Ring1Slot: "ring", Utility1Slot: "potion", Utility1SlotQuantity: 4},
	}
	got, err := partyAvailable(characters)
	if err != nil {
		t.Fatal(err)
	}
	if got["ring"] != 5 || got["potion"] != 4 {
		t.Fatalf("available = %v", got)
	}
	failure := errors.New("bank unavailable")
	account.BankItems = func() ([]schemas.SimpleItemSchema, error) { return nil, failure }
	_, err = partyAvailable(characters)
	if !errors.Is(err, failure) {
		t.Fatalf("bank error = %v", err)
	}
}

func TestPartyLoadoutsAvailable(t *testing.T) {
	characters := []schemas.CharacterSchema{{Level: 40}, {Level: 40}}
	available := map[string]int{"ring": 2, "artifact": 2, "potion": 1}
	loadouts := []map[string]string{
		{"ring1": "ring", "artifact1": "artifact", "utility1": "potion"},
		{"ring1": "ring", "artifact1": "artifact", "utility1": "potion"},
	}
	if !partyLoadoutsAvailable(characters, loadouts, available, false) {
		t.Fatal("valid shared allocation rejected")
	}
	available["ring"] = 1
	if partyLoadoutsAvailable(characters, loadouts, available, false) {
		t.Fatal("shared equipment quantity exceeded")
	}
	available["ring"] = 2
	loadouts[0]["artifact2"] = "artifact"
	if partyLoadoutsAvailable(characters, loadouts, available, false) {
		t.Fatal("duplicate artifact accepted")
	}
	delete(loadouts[0], "artifact2")
	loadouts[0]["utility2"] = "potion"
	if partyLoadoutsAvailable(characters, loadouts, available, false) {
		t.Fatal("duplicate utility accepted")
	}
	delete(loadouts[0], "utility2")
	available["potion"] = 0
	if partyLoadoutsAvailable(characters, loadouts, available, false) {
		t.Fatal("unavailable utility accepted")
	}
}

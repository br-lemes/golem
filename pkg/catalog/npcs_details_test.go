package catalog

import "testing"

func TestNPCsSmoke(t *testing.T) {
	if len(Npcs().All()) == 0 {
		t.Fatal("NPC details catalog is empty")
	}
	if len(Npcs().Items().All()) == 0 {
		t.Fatal("NPC items catalog is empty")
	}
	if len(Npcs().Buyers().All()) == 0 {
		t.Fatal("NPC buyers catalog is empty")
	}
}

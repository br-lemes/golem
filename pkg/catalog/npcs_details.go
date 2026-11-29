package catalog

import (
	_ "embed"

	"github.com/br-lemes/golem/pkg/schemas"
)

//go:embed npcs_details.json
var npcsDetails []byte

type npcCatalog struct {
	*store[schemas.NPCSchema, string]
	buyers *view[schemas.NPCSchema, string]
	items  *store[schemas.NPCItemSchema, string]
}

func Npcs() *npcCatalog {
	return npcsCatalog
}

func (c *npcCatalog) Buyers() *view[schemas.NPCSchema, string] {
	return c.buyers
}

func (c *npcCatalog) Items() *store[schemas.NPCItemSchema, string] {
	return c.items
}

var npcsCatalog = func() *npcCatalog {
	base := newStore(jsonLoader[schemas.NPCSchema](npcsDetails), func(item *schemas.NPCSchema) string {
		return item.Code
	})
	return &npcCatalog{
		store: base,
		buyers: base.View(func(npc *schemas.NPCSchema) bool {
			if npc.Items == nil {
				//+gocover:ignore:block all NPCs include item data
				return false
			}
			for _, item := range *npc.Items {
				if item.SellPrice != nil && *item.SellPrice > 0 {
					return true
				}
			}
			return false
		}),
		items: newStore(func() []schemas.NPCItemSchema {
			var items []schemas.NPCItemSchema
			for _, npc := range base.All() {
				if npc.Items == nil {
					//+gocover:ignore:block all NPCs include item data
					continue
				}
				for _, item := range *npc.Items {
					items = append(items, schemas.NPCItemSchema{
						BuyPrice:  item.BuyPrice,
						Code:      item.Code,
						Currency:  item.Currency,
						Npc:       npc.Code,
						SellPrice: item.SellPrice,
					})
				}
			}
			return items
		}, func(item *schemas.NPCItemSchema) string { return item.Code }),
	}
}()

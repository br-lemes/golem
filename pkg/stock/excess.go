package stock

import (
	"github.com/br-lemes/golem/pkg/api"
	"github.com/br-lemes/golem/pkg/catalog"
	"github.com/br-lemes/golem/pkg/models"
)

type ItemExcess struct {
	Current  int `json:"current"`
	Quantity int `json:"quantity"`
	Excess   int `json:"excess"`
}

func Excess(stocks []models.Stock, sell string) (map[string]ItemExcess, error) {
	characters, err := api.AccountsCharacters("")
	if err != nil {
		return nil, err
	}
	items, err := api.MyBankItems()
	if err != nil {
		return nil, err
	}
	bank, err := api.MyBank()
	if err != nil {
		return nil, err
	}
	quantities := itemQuantities(items, characters)
	quantities["gold"] = goldQuantity(bank.Gold, characters)
	return excess(stocks, quantities, sell, sellable), nil
}

func excess(stocks []models.Stock, quantities map[string]int, sell string, sellable func(string, string) bool) map[string]ItemExcess {
	result := map[string]ItemExcess{}
	required := ReservedQuantities(stocks, quantities)
	for _, stock := range stocks {
		if !stock.Enabled || stock.Mode != models.StockModeExact {
			continue
		}
		if (sell != "" && !sellable(stock.Code, sell)) || (sell == "" && sellable(stock.Code, "")) {
			continue
		}
		current := quantities[stock.Code]
		if current > required[stock.Code] {
			result[stock.Code] = ItemExcess{
				Current:  current,
				Quantity: stock.Quantity,
				Excess:   current - required[stock.Code],
			}
		}
	}
	return result
}

func ReservedQuantities(stocks []models.Stock, quantities map[string]int) map[string]int {
	required, _ := recipeRequirements(catalogItems(), npcOffers(), directRequirements(configured(stocks), quantities, false), quantities)
	return required
}

func sellable(code, npc string) bool {
	item, ok := catalog.Npcs().Items().Get(code)
	return ok && item.SellPrice != nil && *item.SellPrice > 0 && (npc == "" || npc == "all" || item.Npc == npc)
}

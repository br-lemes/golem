package routine

import (
	"fmt"

	"github.com/br-lemes/golem/pkg/api"
	"github.com/br-lemes/golem/pkg/schemas"
)

func RecoverSellOrders(character schemas.CharacterSchema, code string, quantity int, movement MoveOptions) (schemas.CharacterSchema, error) {
	//+gocover:ignore:block production wrapper over tested implementation
	return recoverSellOrders(defaultDeps, character, code, quantity, movement)
}

func recoverSellOrders(d deps, character schemas.CharacterSchema, code string, quantity int, movement MoveOptions) (schemas.CharacterSchema, error) {
	if quantity <= 0 {
		return character, nil
	}
	orders, err := d.myGrandexchangeOrders(api.MyGrandexchangeOrdersOptions{
		Code: code,
		Type: "sell",
	})
	if err != nil {
		return character, err
	}
	for _, order := range orders {
		if quantity <= 0 {
			break
		}
		if order.Code != code || order.Type != "sell" || order.Quantity <= 0 {
			continue
		}
		character, err = move(d, character, "grand_exchange", movement)
		if err != nil {
			return character, err
		}
		cancel, err := d.myActionGrandexchangeCancel(character.Name, schemas.GECancelOrderSchema{
			Id: order.Id,
		})
		if err != nil {
			return character, err
		}
		character = cancel.Character
		recovered := cancel.Order.Quantity
		if recovered > quantity {
			relisted, err := d.myActionGrandexchangeCreateSellOrder(character.Name, schemas.GEOrderCreationSchema{
				Code:     code,
				Price:    order.Price,
				Quantity: recovered - quantity,
			})
			if err != nil {
				return character, fmt.Errorf("relist remainder of order %s: %w", order.Id, err)
			}
			character = relisted.Character
		}
		quantity -= min(quantity, recovered)
	}
	return character, nil
}

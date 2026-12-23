package routine

import (
	"errors"
	"testing"

	"github.com/br-lemes/golem/pkg/api"
	"github.com/br-lemes/golem/pkg/schemas"
)

func TestTaskItemRecoverOrders(t *testing.T) {
	orders := []schemas.GEOrderSchema{
		{Id: "other", Code: "other", Type: "sell", Quantity: 10},
		{Id: "first", Code: "plank", Type: "sell", Quantity: 3, Price: 7},
		{Id: "second", Code: "plank", Type: "sell", Quantity: 10, Price: 9},
		{Id: "third", Code: "plank", Type: "sell", Quantity: 10, Price: 11},
	}
	var cancelled []string
	var created []schemas.GEOrderCreationSchema
	character := schemas.CharacterSchema{
		Name:  "hero",
		Task:  "plank",
		Layer: "overworld",
	}
	d := deps{
		myGrandexchangeOrders: func(options api.MyGrandexchangeOrdersOptions) ([]schemas.GEOrderSchema, error) {
			if options.Code != "plank" || options.Type != "sell" {
				t.Fatalf("unexpected options: %+v", options)
			}
			return orders, nil
		},
		myActionMove: func(_ string, x, y int) (schemas.CharacterMovementDataSchema, error) {
			character.X, character.Y = x, y
			return schemas.CharacterMovementDataSchema{Character: character}, nil
		},
		myActionGrandexchangeCancel: func(name string, request schemas.GECancelOrderSchema) (schemas.GETransactionListSchema, error) {
			cancelled = append(cancelled, request.Id)
			quantity := 2
			if request.Id == "second" {
				quantity = 6
			}
			return schemas.GETransactionListSchema{
				Character: character,
				Order:     schemas.GETransactionSchema{Quantity: quantity},
			}, nil
		},
		myActionGrandexchangeCreateSellOrder: func(name string, request schemas.GEOrderCreationSchema) (schemas.GEOrderTransactionSchema, error) {
			created = append(created, request)
			return schemas.GEOrderTransactionSchema{Character: character}, nil
		},
	}
	_, err := recoverSellOrders(d, character, "plank", 5, MoveOptions{
		NoTeleport: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(cancelled) != 2 || cancelled[0] != "first" || cancelled[1] != "second" {
		t.Fatalf("cancelled = %v", cancelled)
	}
	if len(created) != 1 || created[0] != (schemas.GEOrderCreationSchema{
		Code:     "plank",
		Price:    9,
		Quantity: 3,
	}) {
		t.Fatalf("created = %+v", created)
	}
}

func TestTaskItemRecoverOrdersPropagatesErrors(t *testing.T) {
	want := errors.New("orders unavailable")
	d := deps{
		myGrandexchangeOrders: func(api.MyGrandexchangeOrdersOptions) ([]schemas.GEOrderSchema, error) {
			return nil, want
		},
	}
	_, err := recoverSellOrders(d, schemas.CharacterSchema{}, "plank", 1, MoveOptions{})
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want %v", err, want)
	}
}

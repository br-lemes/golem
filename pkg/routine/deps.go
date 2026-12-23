package routine

import (
	"github.com/br-lemes/golem/pkg/api"
	"github.com/br-lemes/golem/pkg/schemas"
)

type deps struct {
	characters                           func(name string) (schemas.CharacterSchema, error)
	getEvent                             func(string) (*schemas.ActiveEventSchema, error)
	hasAchievement                       func(string) (bool, error)
	myActionBankDepositGold              func(name string, quantity int) (schemas.BankGoldTransactionSchema, error)
	myActionBankDepositItem              func(name string, items []schemas.SimpleItemSchema) (schemas.BankItemTransactionSchema, error)
	myActionBankWithdrawGold             func(name string, quantity int) (schemas.BankGoldTransactionSchema, error)
	myActionBankWithdrawItem             func(name string, items []schemas.SimpleItemSchema) (schemas.BankItemTransactionSchema, error)
	myActionDelete                       func(name string, item schemas.SimpleItemSchema) (schemas.DeleteItemSchema, error)
	myActionEquip                        func(name string, equips []schemas.EquipSchema) (schemas.EquipmentTransactionSchema, error)
	myActionGrandexchangeCancel          func(name string, cancel schemas.GECancelOrderSchema) (schemas.GETransactionListSchema, error)
	myActionGrandexchangeCreateSellOrder func(name string, order schemas.GEOrderCreationSchema) (schemas.GEOrderTransactionSchema, error)
	myActionMove                         func(name string, x, y int) (schemas.CharacterMovementDataSchema, error)
	myActionRest                         func(name string) (schemas.CharacterRestDataSchema, error)
	myActionTransition                   func(name string) (schemas.CharacterTransitionDataSchema, error)
	myActionUnequip                      func(name string, unequips []schemas.UnequipSchema) (schemas.EquipmentTransactionSchema, error)
	myActionUse                          func(name string, item schemas.SimpleItemSchema) (schemas.UseItemSchema, error)
	myBankItems                          func() ([]schemas.SimpleItemSchema, error)
	myGrandexchangeOrders                func(api.MyGrandexchangeOrdersOptions) ([]schemas.GEOrderSchema, error)
}

var defaultDeps = deps{
	characters:                           api.Characters,
	getEvent:                             api.GetEvent,
	hasAchievement:                       api.HasAchievement,
	myActionBankDepositGold:              api.MyActionBankDepositGold,
	myActionBankDepositItem:              api.MyActionBankDepositItem,
	myActionBankWithdrawGold:             api.MyActionBankWithdrawGold,
	myActionBankWithdrawItem:             api.MyActionBankWithdrawItem,
	myActionDelete:                       api.MyActionDelete,
	myActionEquip:                        api.MyActionEquip,
	myActionGrandexchangeCancel:          api.MyActionGrandexchangeCancel,
	myActionGrandexchangeCreateSellOrder: api.MyActionGrandexchangeCreateSellOrder,
	myActionMove:                         api.MyActionMove,
	myActionRest:                         api.MyActionRest,
	myActionTransition:                   api.MyActionTransition,
	myActionUnequip:                      api.MyActionUnequip,
	myActionUse:                          api.MyActionUse,
	myBankItems:                          api.MyBankItems,
	myGrandexchangeOrders:                api.MyGrandexchangeOrders,
}

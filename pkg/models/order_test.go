package models

import (
	"math"
	"testing"
)

func TestOrderValidationAndRoundedTotals(t *testing.T) {
	order := &Order{OwnerID: 1, TaxRate: .05, Items: []*Item{{ProductID: 1, Quantity: 3, UnitPrice: 1.99}}}
	if err := ValidateOrderInput(order); err != nil {
		t.Fatal(err)
	}
	if err := SetOrderTotals(order); err != nil {
		t.Fatal(err)
	}
	if order.Subtotal != 5.97 || order.Tax != .30 || order.Total != 6.27 {
		t.Fatalf("unexpected totals: %+v", order)
	}
	for name, input := range map[string]*Order{
		"nil":           nil,
		"no owner":      {Items: order.Items},
		"empty":         {OwnerID: 1},
		"null item":     {OwnerID: 1, Items: []*Item{nil}},
		"zero quantity": {OwnerID: 1, Items: []*Item{{ProductID: 1}}},
		"duplicate":     {OwnerID: 1, Items: []*Item{{ProductID: 1, Quantity: 1}, {ProductID: 1, Quantity: 2}}},
	} {
		t.Run(name, func(t *testing.T) {
			if err := ValidateOrderInput(input); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestProductAcceptsEmojiAndRejectsInvalidMoney(t *testing.T) {
	p := Product{Name: "Fruit", Symbol: "🍎", Price: 1.99}
	if err := p.IsValid(); err != nil {
		t.Fatal(err)
	}
	p.Symbol = "👨‍👩‍👧‍👦"
	if err := p.IsValid(); err != nil {
		t.Fatal(err)
	}
	for _, price := range []float64{0, -1, 1.999, math.Inf(1), math.NaN()} {
		p.Price = price
		if err := p.IsValid(); err == nil {
			t.Fatalf("accepted invalid price %v", price)
		}
	}
}

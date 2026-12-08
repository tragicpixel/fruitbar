package models

import (
	"errors"
	"fmt"
	"math"

	"gorm.io/gorm"
)

// PaymentInfo records a demo payment only: cash=true means cash; false means mock.
// No payment credentials are accepted or stored by this sample application.
type PaymentInfo struct {
	Cash bool `json:"cash"`
}

// Order is an order with server-calculated prices and totals in dollars.
type Order struct {
	gorm.Model
	Version     int64       `json:"version" gorm:"not null;default:1"`
	OwnerID     uint        `json:"ownerid" gorm:"index;not null"`
	OwnerName   string      `json:"ownername,omitempty" gorm:"-"`
	Items       []*Item     `json:"items"`
	PaymentInfo PaymentInfo `json:"paymentinfo" gorm:"embedded"`
	TaxRate     float64     `json:"taxrate"`
	Subtotal    float64     `json:"subtotal"`
	Tax         float64     `json:"tax"`
	Total       float64     `json:"total"`
}

// ValidateOrderInput validates user-editable order values without trusting totals.
func ValidateOrderInput(order *Order) error {
	if order == nil || order.OwnerID == 0 {
		return errors.New("ownerid must be greater than zero")
	}
	if len(order.Items) == 0 || len(order.Items) > 100 {
		return errors.New("an order must have between 1 and 100 items")
	}
	seen := make(map[uint]bool, len(order.Items))
	for _, item := range order.Items {
		if item == nil {
			return errors.New("items must not contain null")
		}
		if err := item.ValidateProductID(); err != nil {
			return err
		}
		if err := item.ValidateQuantity(); err != nil {
			return err
		}
		if seen[item.ProductID] {
			return fmt.Errorf("duplicate productid: %d", item.ProductID)
		}
		seen[item.ProductID] = true
	}
	return nil
}

// SetOrderTotals sums integer cents and rounds tax once for the whole order.
func SetOrderTotals(order *Order) error {
	if order == nil {
		return errors.New("order is required")
	}
	if math.IsNaN(order.TaxRate) || math.IsInf(order.TaxRate, 0) || order.TaxRate < 0 || order.TaxRate > 1 {
		return errors.New("tax rate must be between zero and one")
	}
	var cents int64
	for _, item := range order.Items {
		if item == nil || item.Quantity <= 0 || item.Quantity > 1000000 || math.IsNaN(item.UnitPrice) || math.IsInf(item.UnitPrice, 0) || item.UnitPrice <= 0 || item.UnitPrice > 1000000 {
			return errors.New("invalid item price or quantity")
		}
		line := int64(math.Round(item.UnitPrice*100)) * int64(item.Quantity)
		if line > 9007199254740991-cents {
			return errors.New("order total is too large")
		}
		cents += line
	}
	tax := int64(math.Round(float64(cents) * order.TaxRate))
	if tax > 9007199254740991-cents {
		return errors.New("order total is too large")
	}
	order.Subtotal = float64(cents) / 100
	order.Tax = float64(tax) / 100
	order.Total = float64(cents+tax) / 100
	return nil
}

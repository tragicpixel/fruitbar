package models

import (
	"errors"

	"gorm.io/gorm"
)

// Item records the quantity and saved unit price of a product in an order.
type Item struct {
	gorm.Model
	OrderID   uint    `json:"orderid"`
	ProductID uint    `json:"productid"`
	Quantity  int     `json:"quantity"`
	UnitPrice float64 `json:"unitprice"`
}

func (i *Item) ValidateOrderID() error {
	if i.OrderID <= 0 {
		return errors.New("orderid must be greater than zero")
	}
	return nil
}

func (i *Item) ValidateProductID() error {
	if i.ProductID <= 0 {
		return errors.New("productid must be greater than zero")
	}
	return nil
}

func (i *Item) ValidateQuantity() error {
	if i.Quantity <= 0 || i.Quantity > 1000000 {
		return errors.New("quantity must be between 1 and 1000000")
	}
	return nil
}

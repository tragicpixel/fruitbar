package models

import (
	"errors"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"
)

// Product represents a product that can be purchased in individual units and added as items to an order.
type Product struct {
	gorm.Model
	Version int64 `json:"version" gorm:"not null;default:1"`
	// Name of the product.
	Name string `json:"name"`
	// Optional display symbol; emoji may contain multiple Unicode code points.
	Symbol string `json:"symbol"`
	// Price of the product, in dollars.
	Price float64 `json:"price"`
	// Number of the product currently in stock.
	NumInStock int `json:"numInStock"`
}

func (p *Product) IsValid() error {
	errMsgPrefix := "failed to validate product: "
	err := p.nameIsValid()
	if err != nil {
		return errors.New(errMsgPrefix + err.Error())
	}
	err = p.symbolIsValid()
	if err != nil {
		return errors.New(errMsgPrefix + err.Error())
	}
	err = p.priceIsValid()
	if err != nil {
		return errors.New(errMsgPrefix + err.Error())
	}
	err = p.numInStockIsValid()
	if err != nil {
		return errors.New(errMsgPrefix + err.Error())
	}
	return nil
}

func (p *Product) PartialUpdateIsValid(selectedFields []string) error {
	var err error
	for _, field := range selectedFields {
		switch field {
		case "name":
			err = p.nameIsValid()
		case "symbol":
			err = p.symbolIsValid()
		case "price":
			err = p.priceIsValid()
		case "numInStock":
			err = p.numInStockIsValid()
		default:
			err = fmt.Errorf("field name is invalid: %s", field)
		}
		if err != nil {
			return err
		}
	}
	return nil
}

func (p *Product) nameIsValid() error {
	if len(strings.TrimSpace(p.Name)) < 1 || len(p.Name) > 100 {
		return errors.New("name must contain 1 to 100 characters")
	}
	return nil
}

func (p *Product) symbolIsValid() error {
	if !utf8.ValidString(p.Symbol) || utf8.RuneCountInString(p.Symbol) > 16 {
		return errors.New("symbol must contain at most 16 Unicode code points")
	}
	return nil
}

func (p *Product) priceIsValid() error {
	if math.IsNaN(p.Price) || math.IsInf(p.Price, 0) || p.Price <= 0 || p.Price > 1000000 || math.Abs(p.Price*100-math.Round(p.Price*100)) > 0.000001 {
		return errors.New("price must be between 0.01 and 1000000.00 with at most two decimal places")
	}
	return nil
}

func (p *Product) numInStockIsValid() error {
	if p.NumInStock < 0 {
		return fmt.Errorf("numInStock must be greater than or equal to zero, got %d", p.NumInStock)
	} else {
		return nil
	}
}

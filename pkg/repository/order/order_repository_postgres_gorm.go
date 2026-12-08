package order

import (
	"context"
	"errors"
	"fmt"
	"sort"

	"github.com/tragicpixel/fruitbar/pkg/models"
	"github.com/tragicpixel/fruitbar/pkg/repository"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var ErrInvalidOrder = errors.New("invalid order")
var ErrForbidden = errors.New("order is owned by another user")

type PostgresOrderRepo struct{ DB *gorm.DB }

func NewPostgresOrderRepo(db *gorm.DB) repository.Order { return &PostgresOrderRepo{DB: db} }

func (r *PostgresOrderRepo) Count(ctx context.Context, seek *repository.PageSeekOptions) (_ int64, err error) {
	ctx, cancel := repository.DatabaseContext(ctx)
	defer cancel()
	defer func() { err = repository.ContextError(ctx, err) }()
	db, err := repository.ApplyListFilters(r.DB.WithContext(ctx).Model(&models.Order{}), seek, repository.ListOrders)
	if err != nil {
		return 0, err
	}
	var n int64
	err = db.Count(&n).Error
	return n, err
}
func (r *PostgresOrderRepo) Fetch(ctx context.Context, seek *repository.PageSeekOptions) (_ []*models.Order, err error) {
	ctx, cancel := repository.DatabaseContext(ctx)
	defer cancel()
	defer func() { err = repository.ContextError(ctx, err) }()
	db, err := repository.ApplyListFilters(r.DB.WithContext(ctx), seek, repository.ListOrders)
	if err != nil {
		return nil, err
	}
	db, err = repository.ApplyListPage(db, seek, repository.ListOrders)
	if err != nil {
		return nil, err
	}
	orders := make([]*models.Order, 0)
	if err := db.Preload("Items", func(db *gorm.DB) *gorm.DB { return db.Order("id ASC") }).Find(&orders).Error; err != nil {
		return nil, err
	}
	if err := populateOwnerNames(r.DB.WithContext(ctx), orders); err != nil {
		return nil, err
	}
	if seek.Direction == repository.SeekDirectionBefore {
		sort.Slice(orders, func(i, j int) bool { return orders[i].ID < orders[j].ID })
	}
	return orders, nil
}

// populateOwnerNames reads only the public account projection for this page.
// It shares Fetch's context so the extra query cannot extend its database budget.
func populateOwnerNames(db *gorm.DB, orders []*models.Order) error {
	if len(orders) == 0 {
		return nil
	}
	ids := make([]uint, 0, len(orders))
	names := make(map[uint]string, len(orders))
	for _, order := range orders {
		if _, seen := names[order.OwnerID]; !seen {
			ids = append(ids, order.OwnerID)
			names[order.OwnerID] = ""
		}
	}
	var accounts []models.AccountOption
	if err := db.Model(&models.User{}).Select("id", "name").Where("id IN ?", ids).Find(&accounts).Error; err != nil {
		return err
	}
	if len(accounts) != len(ids) {
		return errors.New("one or more order owners are unavailable")
	}
	for _, account := range accounts {
		names[account.ID] = account.Name
	}
	for _, order := range orders {
		order.OwnerName = names[order.OwnerID]
	}
	return nil
}

func (r *PostgresOrderRepo) Exists(ctx context.Context, id uint) (_ bool, err error) {
	ctx, cancel := repository.DatabaseContext(ctx)
	defer cancel()
	defer func() { err = repository.ContextError(ctx, err) }()
	var n int64
	err = r.DB.WithContext(ctx).Model(&models.Order{}).Where("id = ?", id).Count(&n).Error
	return n > 0, err
}
func (r *PostgresOrderRepo) GetByID(ctx context.Context, id uint) (_ *models.Order, err error) {
	ctx, cancel := repository.DatabaseContext(ctx)
	defer cancel()
	defer func() { err = repository.ContextError(ctx, err) }()
	var o models.Order
	err = r.DB.WithContext(ctx).Preload("Items", func(db *gorm.DB) *gorm.DB { return db.Order("id ASC") }).First(&o, id).Error
	if err != nil {
		return nil, err
	}
	return &o, nil
}

// prepare validates references and locks them until the complete order write commits.
func prepare(tx *gorm.DB, o *models.Order, oldItems []*models.Item) error {
	if err := models.ValidateOrderInput(o); err != nil {
		return fmt.Errorf("%w: %s", ErrInvalidOrder, err)
	}
	var owner models.User
	if err := tx.Clauses(clause.Locking{Strength: "KEY SHARE"}).First(&owner, o.OwnerID).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return fmt.Errorf("%w: owner does not exist", ErrInvalidOrder)
		}
		return err
	}
	ids := make([]uint, 0, len(o.Items))
	for _, i := range o.Items {
		ids = append(ids, i.ProductID)
	}
	var products []models.Product
	if err := tx.Clauses(clause.Locking{Strength: "SHARE"}).Order("id ASC").Where("id IN ?", ids).Find(&products).Error; err != nil {
		return err
	}
	if len(products) != len(ids) {
		return fmt.Errorf("%w: one or more products do not exist", ErrInvalidOrder)
	}
	prices := make(map[uint]float64, len(products))
	for _, p := range products {
		prices[p.ID] = p.Price
	}
	for _, i := range oldItems {
		if i.UnitPrice > 0 {
			prices[i.ProductID] = i.UnitPrice
		}
	}
	for _, i := range o.Items {
		i.Model = gorm.Model{}
		i.OrderID = o.ID
		i.UnitPrice = prices[i.ProductID]
	}
	if err := models.SetOrderTotals(o); err != nil {
		return fmt.Errorf("%w: %s", ErrInvalidOrder, err)
	}
	return nil
}
func (r *PostgresOrderRepo) Create(ctx context.Context, o *models.Order) (_ uint, _ []uint, err error) {
	ctx, cancel := repository.DatabaseContext(ctx)
	defer cancel()
	defer func() { err = repository.ContextError(ctx, err) }()
	err = r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		o.Model = gorm.Model{}
		o.Version = 1
		if err := prepare(tx, o, nil); err != nil {
			return err
		}
		return tx.Create(o).Error
	})
	if err != nil {
		return 0, nil, err
	}
	ids := make([]uint, 0, len(o.Items))
	for _, i := range o.Items {
		ids = append(ids, i.ID)
	}
	return o.ID, ids, nil
}
func (r *PostgresOrderRepo) Update(ctx context.Context, o *models.Order, fields []string, ownerID ...uint) (_ *models.Order, err error) {
	ctx, cancel := repository.DatabaseContext(ctx)
	defer cancel()
	defer func() { err = repository.ContextError(ctx, err) }()
	if err := models.ValidateVersion(o.Version); err != nil {
		return nil, err
	}
	var updated models.Order
	err = r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Preload("Items").First(&updated, o.ID).Error; err != nil {
			return err
		}
		if len(ownerID) > 0 && updated.OwnerID != ownerID[0] {
			return ErrForbidden
		}
		if updated.Version != o.Version || updated.Version >= models.MaxVersion {
			return repository.ErrConflict
		}
		oldItems := updated.Items
		if len(fields) == 0 {
			updated.OwnerID = o.OwnerID
			updated.Items = o.Items
			updated.PaymentInfo = o.PaymentInfo
		} else {
			for _, f := range fields {
				switch f {
				case "ownerid":
					updated.OwnerID = o.OwnerID
				case "items":
					updated.Items = o.Items
				case "paymentinfo":
					updated.PaymentInfo = o.PaymentInfo
				default:
					return fmt.Errorf("%w: field %s is not editable", ErrInvalidOrder, f)
				}
			}
		}
		if len(ownerID) > 0 && updated.OwnerID != ownerID[0] {
			return ErrForbidden
		}
		updated.TaxRate = o.TaxRate
		if err := prepare(tx, &updated, oldItems); err != nil {
			return err
		}
		values := map[string]interface{}{"owner_id": updated.OwnerID, "cash": updated.PaymentInfo.Cash, "tax_rate": updated.TaxRate, "subtotal": updated.Subtotal, "tax": updated.Tax, "total": updated.Total, "version": updated.Version + 1}
		// Items are replaced explicitly below so GORM cannot save them twice.
		if err := tx.Model(&updated).Omit(clause.Associations).Updates(values).Error; err != nil {
			return err
		}
		if err := tx.Unscoped().Where("order_id = ?", updated.ID).Delete(&models.Item{}).Error; err != nil {
			return err
		}
		for _, item := range updated.Items {
			item.OrderID = updated.ID
			if err := tx.Create(item).Error; err != nil {
				return err
			}
		}
		return tx.Preload("Items", func(db *gorm.DB) *gorm.DB { return db.Order("id ASC") }).First(&updated, updated.ID).Error
	})
	if err != nil {
		return nil, err
	}
	return &updated, nil
}
func (r *PostgresOrderRepo) Delete(ctx context.Context, id uint, version int64, ownerID ...uint) (err error) {
	ctx, cancel := repository.DatabaseContext(ctx)
	defer cancel()
	defer func() { err = repository.ContextError(ctx, err) }()
	if err := models.ValidateVersion(version); err != nil {
		return err
	}
	return r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var o models.Order
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&o, id).Error; err != nil {
			return err
		}
		if len(ownerID) > 0 && o.OwnerID != ownerID[0] {
			return ErrForbidden
		}
		if o.Version != version {
			return repository.ErrConflict
		}
		if err := tx.Unscoped().Where("order_id = ?", id).Delete(&models.Item{}).Error; err != nil {
			return err
		}
		return tx.Unscoped().Delete(&o).Error
	})
}

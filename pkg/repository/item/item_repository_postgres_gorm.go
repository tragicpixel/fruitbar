package item

import (
	"context"
	"errors"
	"fmt"
	"github.com/tragicpixel/fruitbar/pkg/models"
	"github.com/tragicpixel/fruitbar/pkg/repository"
	"gorm.io/gorm"
	"sort"
)

type PostgresItemRepo struct{ DB *gorm.DB }

func NewPostgresItemRepo(db *gorm.DB) repository.Item { return &PostgresItemRepo{DB: db} }
func seekQuery(db *gorm.DB, s *repository.PageSeekOptions) (*gorm.DB, error) {
	switch s.Direction {
	case repository.SeekDirectionBefore:
		return db.Where("id < ?", s.StartId), nil
	case repository.SeekDirectionAfter:
		return db.Where("id > ?", s.StartId), nil
	case repository.SeekDirectionNone:
		return db, nil
	default:
		return nil, errors.New("invalid seek direction")
	}
}
func (r *PostgresItemRepo) Count(ctx context.Context, s *repository.PageSeekOptions) (_ int64, err error) {
	ctx, cancel := repository.DatabaseContext(ctx)
	defer cancel()
	defer func() { err = repository.ContextError(ctx, err) }()
	db, err := seekQuery(r.DB.WithContext(ctx).Model(&models.Item{}), s)
	if err != nil {
		return 0, err
	}
	var n int64
	err = db.Count(&n).Error
	return n, err
}
func (r *PostgresItemRepo) Fetch(ctx context.Context, s *repository.PageSeekOptions) (_ []*models.Item, err error) {
	ctx, cancel := repository.DatabaseContext(ctx)
	defer cancel()
	defer func() { err = repository.ContextError(ctx, err) }()
	db, err := seekQuery(r.DB.WithContext(ctx), s)
	if err != nil {
		return nil, err
	}
	ordering := "id ASC"
	if s.Direction == repository.SeekDirectionBefore {
		ordering = "id DESC"
	}
	items := make([]*models.Item, 0)
	err = db.Order(ordering).Limit(s.RecordLimit).Find(&items).Error
	if s.Direction == repository.SeekDirectionBefore {
		sort.Slice(items, func(i, j int) bool { return items[i].ID < items[j].ID })
	}
	return items, err
}
func (r *PostgresItemRepo) Exists(ctx context.Context, id uint) (_ bool, err error) {
	ctx, cancel := repository.DatabaseContext(ctx)
	defer cancel()
	defer func() { err = repository.ContextError(ctx, err) }()
	var n int64
	err = r.DB.WithContext(ctx).Model(&models.Item{}).Where("id = ?", id).Count(&n).Error
	return n > 0, err
}
func (r *PostgresItemRepo) GetByID(ctx context.Context, id uint) (_ *models.Item, err error) {
	ctx, cancel := repository.DatabaseContext(ctx)
	defer cancel()
	defer func() { err = repository.ContextError(ctx, err) }()
	var item models.Item
	err = r.DB.WithContext(ctx).First(&item, id).Error
	if err != nil {
		return nil, err
	}
	return &item, nil
}
func (r *PostgresItemRepo) GetByOrderID(ctx context.Context, id uint) (_ []*models.Item, err error) {
	ctx, cancel := repository.DatabaseContext(ctx)
	defer cancel()
	defer func() { err = repository.ContextError(ctx, err) }()
	items := make([]*models.Item, 0)
	err = r.DB.WithContext(ctx).Where("order_id = ?", id).Order("id ASC").Find(&items).Error
	return items, err
}
func (r *PostgresItemRepo) GetByProductID(ctx context.Context, id uint) (_ []*models.Item, err error) {
	ctx, cancel := repository.DatabaseContext(ctx)
	defer cancel()
	defer func() { err = repository.ContextError(ctx, err) }()
	items := make([]*models.Item, 0)
	err = r.DB.WithContext(ctx).Where("product_id = ?", id).Order("id ASC").Find(&items).Error
	return items, err
}
func (r *PostgresItemRepo) Create(ctx context.Context, i *models.Item) (_ uint, err error) {
	ctx, cancel := repository.DatabaseContext(ctx)
	defer cancel()
	defer func() { err = repository.ContextError(ctx, err) }()
	i.Model = gorm.Model{}
	err = r.DB.WithContext(ctx).Create(i).Error
	return i.ID, err
}
func (r *PostgresItemRepo) Update(ctx context.Context, i *models.Item, fields []string) (_ *models.Item, err error) {
	ctx, cancel := repository.DatabaseContext(ctx)
	defer cancel()
	defer func() { err = repository.ContextError(ctx, err) }()
	if len(fields) == 0 {
		fields = []string{"orderid", "productid", "quantity", "unitprice"}
	}
	values := map[string]interface{}{}
	for _, f := range fields {
		switch f {
		case "orderid":
			values["order_id"] = i.OrderID
		case "productid":
			values["product_id"] = i.ProductID
		case "quantity":
			values["quantity"] = i.Quantity
		case "unitprice":
			values["unit_price"] = i.UnitPrice
		default:
			return nil, fmt.Errorf("field %s is not editable", f)
		}
	}
	var updated models.Item
	err = r.DB.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&models.Item{}).Where("id = ?", i.ID).Updates(values)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			return gorm.ErrRecordNotFound
		}
		return tx.First(&updated, i.ID).Error
	})
	if err != nil {
		return nil, err
	}
	return &updated, nil
}
func (r *PostgresItemRepo) Delete(ctx context.Context, id uint) (err error) {
	ctx, cancel := repository.DatabaseContext(ctx)
	defer cancel()
	defer func() { err = repository.ContextError(ctx, err) }()
	result := r.DB.WithContext(ctx).Unscoped().Delete(&models.Item{}, id)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

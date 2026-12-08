package item

import (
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
func (r *PostgresItemRepo) Count(s *repository.PageSeekOptions) (int64, error) {
	db, err := seekQuery(r.DB.Model(&models.Item{}), s)
	if err != nil {
		return 0, err
	}
	var n int64
	err = db.Count(&n).Error
	return n, err
}
func (r *PostgresItemRepo) Fetch(s *repository.PageSeekOptions) ([]*models.Item, error) {
	db, err := seekQuery(r.DB, s)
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
func (r *PostgresItemRepo) Exists(id uint) (bool, error) {
	var n int64
	err := r.DB.Model(&models.Item{}).Where("id = ?", id).Count(&n).Error
	return n > 0, err
}
func (r *PostgresItemRepo) GetByID(id uint) (*models.Item, error) {
	var item models.Item
	err := r.DB.First(&item, id).Error
	if err != nil {
		return nil, err
	}
	return &item, nil
}
func (r *PostgresItemRepo) GetByOrderID(id uint) ([]*models.Item, error) {
	items := make([]*models.Item, 0)
	err := r.DB.Where("order_id = ?", id).Order("id ASC").Find(&items).Error
	return items, err
}
func (r *PostgresItemRepo) GetByProductID(id uint) ([]*models.Item, error) {
	items := make([]*models.Item, 0)
	err := r.DB.Where("product_id = ?", id).Order("id ASC").Find(&items).Error
	return items, err
}
func (r *PostgresItemRepo) Create(i *models.Item) (uint, error) {
	i.Model = gorm.Model{}
	err := r.DB.Create(i).Error
	return i.ID, err
}
func (r *PostgresItemRepo) Update(i *models.Item, fields []string) (*models.Item, error) {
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
	result := r.DB.Model(&models.Item{}).Where("id = ?", i.ID).Updates(values)
	if result.Error != nil {
		return nil, result.Error
	}
	if result.RowsAffected == 0 {
		return nil, gorm.ErrRecordNotFound
	}
	return r.GetByID(i.ID)
}
func (r *PostgresItemRepo) Delete(id uint) error {
	result := r.DB.Unscoped().Delete(&models.Item{}, id)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

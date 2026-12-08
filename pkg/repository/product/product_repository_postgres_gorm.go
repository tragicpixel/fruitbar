package product

import (
	"errors"
	"fmt"
	"github.com/tragicpixel/fruitbar/pkg/models"
	"github.com/tragicpixel/fruitbar/pkg/repository"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"sort"
)

var ErrInUse = errors.New("product is used by an order and cannot be deleted")

type PostgresProductRepo struct{ DB *gorm.DB }

func NewPostgresProductRepo(db *gorm.DB) repository.Product { return &PostgresProductRepo{DB: db} }
func (r *PostgresProductRepo) Count(s *repository.PageSeekOptions) (int64, error) {
	db, err := repository.ApplyListFilters(r.DB.Model(&models.Product{}), s, repository.ListProducts)
	if err != nil {
		return 0, err
	}
	var n int64
	err = db.Count(&n).Error
	return n, err
}
func (r *PostgresProductRepo) Fetch(s *repository.PageSeekOptions) ([]*models.Product, error) {
	db, err := repository.ApplyListFilters(r.DB, s, repository.ListProducts)
	if err != nil {
		return nil, err
	}
	db, err = repository.ApplyListPage(db, s, repository.ListProducts)
	if err != nil {
		return nil, err
	}
	p := make([]*models.Product, 0)
	err = db.Find(&p).Error
	if s.Direction == repository.SeekDirectionBefore {
		sort.Slice(p, func(i, j int) bool { return p[i].ID < p[j].ID })
	}
	return p, err
}
func (r *PostgresProductRepo) Exists(id uint) (bool, error) {
	var n int64
	err := r.DB.Model(&models.Product{}).Where("id = ?", id).Count(&n).Error
	return n > 0, err
}
func (r *PostgresProductRepo) GetByID(id uint) (*models.Product, error) {
	var p models.Product
	err := r.DB.First(&p, id).Error
	if err != nil {
		return nil, err
	}
	return &p, nil
}
func (r *PostgresProductRepo) Create(p *models.Product) (uint, error) {
	p.Model = gorm.Model{}
	p.Version = 1
	err := r.DB.Create(p).Error
	return p.ID, err
}
func (r *PostgresProductRepo) Update(p *models.Product, fields []string) (*models.Product, error) {
	if err := models.ValidateVersion(p.Version); err != nil {
		return nil, err
	}
	values := map[string]interface{}{}
	if len(fields) == 0 {
		fields = []string{"name", "symbol", "price", "numInStock"}
	}
	for _, f := range fields {
		switch f {
		case "name":
			values["name"] = p.Name
		case "symbol":
			values["symbol"] = p.Symbol
		case "price":
			values["price"] = p.Price
		case "numInStock":
			values["num_in_stock"] = p.NumInStock
		default:
			return nil, fmt.Errorf("field %s is not editable", f)
		}
	}
	var updated models.Product
	err := r.DB.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&updated, p.ID).Error; err != nil {
			return err
		}
		if updated.Version != p.Version || updated.Version >= models.MaxVersion {
			return repository.ErrConflict
		}
		values["version"] = updated.Version + 1
		if err := tx.Model(&updated).Updates(values).Error; err != nil {
			return err
		}
		return tx.First(&updated, p.ID).Error
	})
	if err != nil {
		return nil, err
	}
	return &updated, nil
}
func (r *PostgresProductRepo) Delete(id uint) error {
	return r.DB.Transaction(func(tx *gorm.DB) error {
		var p models.Product
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&p, id).Error; err != nil {
			return err
		}
		var n int64
		if err := tx.Unscoped().Model(&models.Item{}).Where("product_id = ?", id).Count(&n).Error; err != nil {
			return err
		}
		if n > 0 {
			return ErrInUse
		}
		return tx.Unscoped().Delete(&p).Error
	})
}

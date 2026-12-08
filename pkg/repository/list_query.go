package repository

import (
	"fmt"
	"strings"

	"github.com/tragicpixel/fruitbar/pkg/models/roles"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	ListProducts = "products"
	ListUsers    = "users"
	ListOrders   = "orders"
)

// ListSortColumn is the shared allowlist for HTTP parsing and SQL ordering.
// Client text is never concatenated into an ORDER BY expression.
func ListSortColumn(resource, sort string) (string, bool) {
	switch resource {
	case ListProducts, ListUsers, ListOrders:
	default:
		return "", false
	}
	switch sort {
	case "id", "created_at", "updated_at":
		return sort, true
	case "name":
		return sort, resource == ListProducts || resource == ListUsers
	case "price":
		return sort, resource == ListProducts
	case "stock":
		return "num_in_stock", resource == ListProducts
	case "role":
		return sort, resource == ListUsers
	case "total":
		return sort, resource == ListOrders
	default:
		return "", false
	}
}

// ApplyListFilters deliberately excludes cursors, offset, ordering and limits so
// Count reports every matching visible record, even when the requested page is empty.
func ApplyListFilters(db *gorm.DB, options *PageSeekOptions, resource string) (*gorm.DB, error) {
	if options == nil {
		return nil, fmt.Errorf("list options are required")
	}
	if _, ok := ListSortColumn(resource, "id"); !ok {
		return nil, fmt.Errorf("invalid resource")
	}
	if options.Search != "" {
		if resource != ListProducts && resource != ListUsers {
			return nil, fmt.Errorf("q is not supported for %s", resource)
		}
		// PostgreSQL treats ! as the explicit escape character; %, _ and ! in
		// the query are literal characters rather than pattern operators.
		literal := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(options.Search)
		db = db.Where("name ILIKE ? ESCAPE '!'", "%"+literal+"%")
	}
	if options.Role != "" {
		if resource != ListUsers {
			return nil, fmt.Errorf("role is not supported for %s", resource)
		}
		if err := roles.IsValid(options.Role); err != nil {
			return nil, err
		}
		db = db.Where("role = ?", options.Role)
	}
	if options.OwnerID != nil {
		if resource != ListOrders || *options.OwnerID == 0 {
			return nil, fmt.Errorf("owner_id is valid only for orders and must be positive")
		}
		db = db.Where("owner_id = ?", *options.OwnerID)
	}
	return db, nil
}

// ApplyListPage applies stable ordering. Legacy before-cursors query backwards;
// the caller reverses those rows before returning their usual ascending order.
func ApplyListPage(db *gorm.DB, options *PageSeekOptions, resource string) (*gorm.DB, error) {
	if options == nil {
		return nil, fmt.Errorf("list options are required")
	}
	sortName, order := options.Sort, options.Order
	if sortName == "" {
		sortName = "id"
	}
	if order == "" {
		order = "asc"
	}
	column, ok := ListSortColumn(resource, sortName)
	if !ok {
		return nil, fmt.Errorf("unsupported sort for %s", resource)
	}
	if order != "asc" && order != "desc" {
		return nil, fmt.Errorf("order must be asc or desc")
	}
	if options.RecordLimit < 1 || options.Offset < 0 {
		return nil, fmt.Errorf("limit must be positive and offset nonnegative")
	}
	legacy := options.Direction == SeekDirectionBefore || options.Direction == SeekDirectionAfter
	if legacy && (sortName != "id" || order != "asc" || options.Offset != 0) {
		return nil, fmt.Errorf("ID cursors require id ascending order and no offset")
	}
	descending := order == "desc"
	switch options.Direction {
	case SeekDirectionBefore:
		db = db.Where("id < ?", options.StartId)
		descending = true
	case SeekDirectionAfter:
		db = db.Where("id > ?", options.StartId)
	case SeekDirectionNone, "":
		db = db.Offset(options.Offset)
	default:
		return nil, fmt.Errorf("invalid seek direction")
	}
	db = db.Order(clause.OrderByColumn{Column: clause.Column{Name: column}, Desc: descending})
	if column != "id" {
		db = db.Order(clause.OrderByColumn{Column: clause.Column{Name: "id"}})
	}
	return db.Limit(options.RecordLimit), nil
}

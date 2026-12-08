package utils

import (
	"net/http/httptest"
	"testing"

	"github.com/tragicpixel/fruitbar/pkg/repository"
)

func TestListOptionsKeepOffsetFiltersAndLegacyCursorsDistinct(t *testing.T) {
	for _, tc := range []struct {
		resource, query, sort, order, search, role string
		offset, limit                              int
		owner                                      uint
		direction                                  string
		cursor                                     uint
	}{
		{"products", "", "id", "asc", "", "", 0, 1000, 0, "none", 0},
		{"products", "offset=20&limit=21&q=+Apple%25_!+&sort=price&order=desc", "price", "desc", " Apple%_! ", "", 20, 21, 0, "none", 0},
		{"products", "q=%2500", "id", "asc", "%00", "", 0, 1000, 0, "none", 0},
		{"users", "q=Jos%C3%A9", "id", "asc", "José", "", 0, 1000, 0, "none", 0},
		{"products", "after_id=9&limit=20", "id", "asc", "", "", 0, 20, 0, "after", 9},
		{"users", "before_id=9&q=alex&role=customer&sort=id&order=asc", "id", "asc", "alex", "customer", 0, 1000, 0, "before", 9},
		{"orders", "offset=0&limit=51&owner_id=7&sort=total&order=desc", "total", "desc", "", "", 0, 51, 7, "none", 0},
	} {
		t.Run(tc.resource+"?"+tc.query, func(t *testing.T) {
			opts, err := GetListOptions(httptest.NewRequest("GET", "/?"+tc.query, nil), 1000, tc.resource)
			if err != nil {
				t.Fatal(err)
			}
			owner := uint(0)
			if opts.OwnerID != nil {
				owner = *opts.OwnerID
			}
			if opts.Sort != tc.sort || opts.Order != tc.order || opts.Search != tc.search || opts.Role != tc.role || opts.Offset != tc.offset || opts.RecordLimit != tc.limit || owner != tc.owner || opts.Direction != tc.direction || opts.StartId != tc.cursor {
				t.Fatalf("unexpected parsed options: %+v", opts)
			}
		})
	}
}

func TestListOptionsRejectInvalidOrAmbiguousParameters(t *testing.T) {
	for _, tc := range []struct{ resource, query string }{
		{"products", "offset=-1"}, {"products", "offset=1.5"}, {"products", "offset="},
		{"products", "offset=0&after_id=0"}, {"products", "offset=20&before_id=5"},
		{"products", "after_id=1&before_id=2"}, {"products", "after_id=1&sort=name"},
		{"products", "before_id=8&order=desc"}, {"products", "sort=total"},
		{"products", "sort=name%3BDROP+TABLE+products"}, {"products", "order=DESC"},
		{"products", "sort="}, {"products", "order="}, {"products", "limit=0"},
		{"products", "limit=1001"}, {"products", "limit=2&limit=3"},
		{"products", "q=a&q=b"}, {"products", "q=%FF"}, {"products", "role=customer"},
		{"products", "q=%00"}, {"users", "q=Jos%C3%A9%00"},
		{"products", "owner_id=1"}, {"products", "unknown=1"},
		{"users", "role=manager"}, {"users", "role="}, {"users", "sort=price"},
		{"orders", "owner_id=0"}, {"orders", "owner_id=-1"}, {"orders", "owner_id=1.2"},
		{"orders", "owner_id=9223372036854775808"}, {"orders", "q=abc"},
		{"orders", "after_id=9223372036854775808"}, {"orders", "sort=name"},
	} {
		t.Run(tc.resource+"?"+tc.query, func(t *testing.T) {
			if opts, err := GetListOptions(httptest.NewRequest("GET", "/?"+tc.query, nil), 1000, tc.resource); err == nil {
				t.Fatalf("accepted invalid params: %+v", opts)
			}
		})
	}
}

func TestAllDocumentedSortFieldsAreAccepted(t *testing.T) {
	for resource, fields := range map[string][]string{
		repository.ListProducts: {"id", "name", "price", "stock", "created_at", "updated_at"},
		repository.ListUsers:    {"id", "name", "role", "created_at", "updated_at"},
		repository.ListOrders:   {"id", "total", "created_at", "updated_at"},
	} {
		for _, field := range fields {
			if _, err := GetListOptions(httptest.NewRequest("GET", "/?sort="+field+"&order=desc&offset=0", nil), 1000, resource); err != nil {
				t.Fatalf("%s %s: %v", resource, field, err)
			}
		}
	}
}

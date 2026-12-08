package utils

import (
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/tragicpixel/fruitbar/pkg/models/roles"
	"github.com/tragicpixel/fruitbar/pkg/repository"
	httputils "github.com/tragicpixel/fruitbar/pkg/utils/http"
)

// GetListOptions validates resource-specific filtering and pagination before any
// repository call. Offset presence is checked even when its explicit value is 0.
func GetListOptions(r *http.Request, maxLimit int, resource string) (*repository.PageSeekOptions, error) {
	if _, ok := repository.ListSortColumn(resource, "id"); !ok {
		return nil, fmt.Errorf("invalid resource")
	}
	query := r.URL.Query()
	for key, values := range query {
		allowed := key == "offset" || key == "limit" || key == "before_id" || key == "after_id" || key == "sort" || key == "order"
		allowed = allowed || key == "q" && (resource == repository.ListProducts || resource == repository.ListUsers)
		allowed = allowed || key == "role" && resource == repository.ListUsers || key == "owner_id" && resource == repository.ListOrders
		if !allowed {
			return nil, fmt.Errorf("query parameter %s is not supported for %s", key, resource)
		}
		if len(values) != 1 {
			return nil, fmt.Errorf("query parameter %s must appear once", key)
		}
	}
	options, err := GetPageSeekOptions(r, maxLimit)
	if err != nil {
		return nil, err
	}
	if uint64(options.StartId) > 1<<63-1 {
		return nil, fmt.Errorf("cursor ID exceeds the database integer range")
	}
	legacy := options.Direction != repository.SeekDirectionNone
	if query.Has("offset") {
		if legacy {
			return nil, fmt.Errorf("offset cannot be combined with before_id or after_id")
		}
		options.Offset, err = httputils.GetQueryParamAsInt(r, "offset")
		if err != nil || options.Offset < 0 {
			return nil, fmt.Errorf("offset must be a nonnegative integer")
		}
	}
	options.Sort, options.Order = "id", "asc"
	if query.Has("sort") {
		options.Sort = query.Get("sort")
	}
	if _, ok := repository.ListSortColumn(resource, options.Sort); !ok {
		return nil, fmt.Errorf("unsupported sort for %s", resource)
	}
	if query.Has("order") {
		options.Order = query.Get("order")
	}
	if options.Order != "asc" && options.Order != "desc" {
		return nil, fmt.Errorf("order must be asc or desc")
	}
	if legacy && (options.Sort != "id" || options.Order != "asc") {
		return nil, fmt.Errorf("ID cursors require sort=id and order=asc")
	}
	options.Search = query.Get("q")
	if !utf8.ValidString(options.Search) {
		return nil, fmt.Errorf("q must be valid UTF-8")
	}
	if strings.ContainsRune(options.Search, '\x00') {
		return nil, fmt.Errorf("q must not contain null characters")
	}
	if query.Has("role") {
		options.Role = query.Get("role")
		if err := roles.IsValid(options.Role); err != nil {
			return nil, err
		}
	}
	if query.Has("owner_id") {
		owner, err := httputils.GetQueryParamAsUint(r, "owner_id")
		if err != nil || owner == 0 || uint64(owner) > 1<<63-1 {
			return nil, fmt.Errorf("owner_id must be a positive integer")
		}
		options.OwnerID = &owner
	}
	return options, nil
}

package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tragicpixel/fruitbar/pkg/models"
	"github.com/tragicpixel/fruitbar/pkg/repository"
	"gorm.io/gorm"
)

type orderListRepo struct {
	repository.Order
	fetched, counted *repository.PageSeekOptions
}

func (r *orderListRepo) Fetch(_ context.Context, options *repository.PageSeekOptions) ([]*models.Order, error) {
	copy := *options
	r.fetched = &copy
	return []*models.Order{{Model: gorm.Model{ID: 7}}}, nil
}
func (r *orderListRepo) Count(_ context.Context, options *repository.PageSeekOptions) (int64, error) {
	copy := *options
	r.counted = &copy
	return 4, nil
}

func TestOrderListOwnerFilterIsAuthorizedBeforeRepositoryCalls(t *testing.T) {
	t.Setenv("FRUITBAR_JWT_SECRET", strings.Repeat("s", 32))
	for _, tc := range []struct {
		name, role, query string
		status            int
		owner             uint
	}{
		{"customer implicit scope", "customer", "offset=1&sort=total&order=desc&limit=2", 200, 1},
		{"customer own filter", "customer", "owner_id=1&offset=0", 200, 1},
		{"customer foreign filter", "customer", "owner_id=2", 403, 0},
		{"customer invalid owner", "customer", "owner_id=0", 400, 0},
		{"admin owner filter", "admin", "owner_id=2&offset=1", 200, 2},
		{"employee unfiltered", "employee", "offset=0", 200, 0},
		{"mixed pagination", "customer", "offset=0&after_id=0", 400, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &orderListRepo{}
			h := &Order{repo: repo, jwtRepo: &orderTestJWT{claims: models.JwtClaim{UserID: 1, UserRole: tc.role}}}
			req := httptest.NewRequest(http.MethodGet, "/orders?"+tc.query, nil)
			req.Header.Set("Authorization", "Bearer test")
			response := httptest.NewRecorder()
			h.GetOrders(response, req)
			if response.Code != tc.status {
				t.Fatalf("status=%d, body=%s", response.Code, response.Body.String())
			}
			if tc.status != 200 {
				if repo.fetched != nil || repo.counted != nil {
					t.Fatal("unauthorized/invalid list reached repository")
				}
				return
			}
			if repo.fetched == nil || repo.counted == nil {
				t.Fatal("missing fetch or count")
			}
			for _, options := range []*repository.PageSeekOptions{repo.fetched, repo.counted} {
				owner := uint(0)
				if options.OwnerID != nil {
					owner = *options.OwnerID
				}
				if owner != tc.owner {
					t.Fatalf("wrong visibility scope: %+v", options)
				}
			}
			if response.Header().Get("Content-Range") != "orders=7-7/4" {
				t.Fatal("filtered total missing from response")
			}
		})
	}
}

type productListRepo struct {
	repository.Product
	fetched, counted *repository.PageSeekOptions
}

func (r *productListRepo) Fetch(_ context.Context, options *repository.PageSeekOptions) ([]*models.Product, error) {
	copy := *options
	r.fetched = &copy
	return []*models.Product{}, nil
}
func (r *productListRepo) Count(_ context.Context, options *repository.PageSeekOptions) (int64, error) {
	copy := *options
	r.counted = &copy
	return 3, nil
}

func TestProductListKeepsSearchInCountForEmptyOffsetPage(t *testing.T) {
	repo := &productListRepo{}
	h := &Product{repo: repo}
	req := httptest.NewRequest(http.MethodGet, "/products?q=Ap%25_!&offset=40&limit=21&sort=stock&order=desc", nil)
	response := httptest.NewRecorder()
	h.GetProducts(response, req)
	if response.Code != 200 || response.Header().Get("Content-Range") != "products=0-0/3" {
		t.Fatalf("unexpected response: %d, %s", response.Code, response.Body.String())
	}
	for _, options := range []*repository.PageSeekOptions{repo.fetched, repo.counted} {
		if options == nil || options.Search != "Ap%_!" {
			t.Fatalf("search lost: %+v", options)
		}
	}
	if repo.fetched.Offset != 40 || repo.fetched.RecordLimit != 21 || repo.fetched.Sort != "stock" || repo.fetched.Order != "desc" {
		t.Fatalf("paging/sort lost: %+v", repo.fetched)
	}
}

type userListRepo struct {
	repository.User
	fetched, counted *repository.PageSeekOptions
}

func (r *userListRepo) Fetch(_ context.Context, options *repository.PageSeekOptions) ([]*models.User, error) {
	copy := *options
	r.fetched = &copy
	return []*models.User{}, nil
}
func (r *userListRepo) Count(_ context.Context, options *repository.PageSeekOptions) (int64, error) {
	copy := *options
	r.counted = &copy
	return 2, nil
}

func TestUserListKeepsSearchAndRoleInCount(t *testing.T) {
	t.Setenv("FRUITBAR_JWT_SECRET", strings.Repeat("s", 32))
	repo := &userListRepo{}
	h := &User{repo: repo, jwtRepo: &orderTestJWT{claims: models.JwtClaim{UserID: 1, UserRole: "admin"}}}
	req := httptest.NewRequest(http.MethodGet, "/users?q=alex&role=customer&offset=20&sort=name&order=asc", nil)
	req.Header.Set("Authorization", "Bearer test")
	response := httptest.NewRecorder()
	h.GetUsers(response, req)
	if response.Code != 200 || response.Header().Get("Content-Range") != "users=0-0/2" {
		t.Fatalf("unexpected response: %d, %s", response.Code, response.Body.String())
	}
	for _, options := range []*repository.PageSeekOptions{repo.fetched, repo.counted} {
		if options == nil || options.Search != "alex" || options.Role != "customer" {
			t.Fatalf("filters lost: %+v", options)
		}
	}
}

func TestNameSearchRejectsNullCharactersBeforeRepositoryCalls(t *testing.T) {
	t.Setenv("FRUITBAR_JWT_SECRET", strings.Repeat("s", 32))
	for _, resource := range []string{"products", "users"} {
		for _, query := range []string{"%00", "%00Apple", "Ap%00ple", "Apple%00"} {
			t.Run(resource+"/"+query, func(t *testing.T) {
				products := &productListRepo{}
				users := &userListRepo{}
				req := httptest.NewRequest(http.MethodGet, "/"+resource+"?q="+query, nil)
				req.Header.Set("Authorization", "Bearer test")
				response := httptest.NewRecorder()
				if resource == "products" {
					h := &Product{repo: products}
					h.GetProducts(response, req)
				} else {
					h := &User{repo: users, jwtRepo: &orderTestJWT{claims: models.JwtClaim{UserID: 1, UserRole: "admin"}}}
					h.GetUsers(response, req)
				}
				if response.Code != http.StatusBadRequest {
					t.Fatalf("status=%d, body=%s", response.Code, response.Body.String())
				}
				if products.fetched != nil || products.counted != nil || users.fetched != nil || users.counted != nil {
					t.Fatal("invalid search reached the repository")
				}
			})
		}
	}
}

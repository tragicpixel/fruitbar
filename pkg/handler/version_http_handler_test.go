package handler

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tragicpixel/fruitbar/pkg/models"
	"github.com/tragicpixel/fruitbar/pkg/repository"
	"gorm.io/gorm"
)

type versionProductRepo struct {
	repository.Product
	called  bool
	version int64
}

func (r *versionProductRepo) Update(_ context.Context, p *models.Product, _ []string) (*models.Product, error) {
	r.called, r.version = true, p.Version
	return nil, repository.ErrConflict
}

type versionUserRepo struct {
	userHandlerRepo
	called  bool
	version int64
}

func (r *versionUserRepo) Update(_ context.Context, u *models.User, _ []string) (*models.User, error) {
	r.called, r.version = true, u.Version
	return nil, repository.ErrConflict
}

type versionOrderRepo struct {
	orderTestRepo
	called  bool
	version int64
}

func (r *versionOrderRepo) Update(_ context.Context, o *models.Order, _ []string, _ ...uint) (*models.Order, error) {
	r.called, r.version = true, o.Version
	return nil, repository.ErrConflict
}

func (r *versionProductRepo) Delete(_ context.Context, _ uint, version int64) error {
	r.called, r.version = true, version
	return repository.ErrConflict
}

func (r *versionUserRepo) Delete(_ context.Context, _ uint, version int64) error {
	r.called, r.version = true, version
	return repository.ErrConflict
}

func (r *versionOrderRepo) Delete(_ context.Context, _ uint, version int64, _ ...uint) error {
	r.called, r.version = true, version
	return repository.ErrConflict
}

func TestDeleteVersionValidationAndConflictContract(t *testing.T) {
	t.Setenv("FRUITBAR_JWT_SECRET", strings.Repeat("s", 32))
	queries := []struct {
		query   string
		version int64
	}{
		{"", 0}, {"&version=", 0}, {"&version=0", 0}, {"&version=-1", 0},
		{"&version=1.5", 0}, {"&version=1e2", 0}, {"&version=%2B1", 0}, {"&version=%201", 0},
		{"&version=9007199254740992", 0}, {"&version=9223372036854775808", 0},
		{"&version=1&version=1", 0}, {"&version=1&version=2", 0}, {"&version=null", 0},
		{"&version=%31&version=%zz", 0}, {"&version=1;version=2", 0},
		{"&version=1", 1}, {"&version=0002", 2}, {"&version=9007199254740991", models.MaxVersion},
	}
	for _, resource := range []string{"products", "users", "orders"} {
		for _, tc := range queries {
			t.Run(resource+tc.query, func(t *testing.T) {
				jwt := &orderTestJWT{claims: models.JwtClaim{UserID: 1, UserRole: "admin"}}
				pr, ur, or := &versionProductRepo{}, &versionUserRepo{}, &versionOrderRepo{}
				var serve http.HandlerFunc
				var called *bool
				var captured *int64
				switch resource {
				case "products":
					serve = (&Product{repo: pr, jwtRepo: jwt}).DeleteProduct
					called, captured = &pr.called, &pr.version
				case "users":
					serve = (&User{repo: ur, jwtRepo: jwt}).DeleteUser
					called, captured = &ur.called, &ur.version
				case "orders":
					serve = (&Order{repo: or, jwtRepo: jwt}).DeleteOrder
					called, captured = &or.called, &or.version
				}
				req := httptest.NewRequest(http.MethodDelete, "/"+resource+"?id=2"+tc.query, nil)
				req.Header.Set("Authorization", "Bearer test")
				response := httptest.NewRecorder()
				serve(response, req)
				if tc.version == 0 {
					if response.Code != http.StatusBadRequest || *called {
						t.Fatalf("invalid deletion precondition reached repository: %d %s", response.Code, response.Body.String())
					}
				} else if response.Code != http.StatusConflict || !*called || *captured != tc.version || !strings.Contains(response.Body.String(), `"kind":"edit_conflict"`) {
					t.Fatalf("incorrect delete conflict contract: %d %s", response.Code, response.Body.String())
				}
			})
		}
	}
}

func TestUpdateVersionValidationAndConflictContract(t *testing.T) {
	t.Setenv("FRUITBAR_JWT_SECRET", strings.Repeat("s", 32))
	for _, resource := range []string{"products", "users", "orders"} {
		for _, version := range []string{"", "0", "-1", "1.5", "9007199254740992", "null", `"1"`, "1"} {
			t.Run(resource+"/"+version, func(t *testing.T) {
				jwt := &orderTestJWT{claims: models.JwtClaim{UserID: 1, UserRole: "admin"}}
				pr, ur, or := &versionProductRepo{}, &versionUserRepo{}, &versionOrderRepo{}
				or.saved = &models.Order{Model: gorm.Model{ID: 2}, OwnerID: 1, Version: 2}
				var serve http.HandlerFunc
				var body string
				var called *bool
				var captured *int64
				field := ""
				if version != "" {
					field = `,"version":` + version
				}
				switch resource {
				case "products":
					serve = (&Product{repo: pr, jwtRepo: jwt}).UpdateProduct
					body = fmt.Sprintf(`{"ID":2%s,"name":"Apple","price":1}`, field)
					called, captured = &pr.called, &pr.version
				case "users":
					serve = (&User{repo: ur, jwtRepo: jwt}).UpdateUser
					body = fmt.Sprintf(`{"id":2%s,"name":"customer","role":"customer"}`, field)
					called, captured = &ur.called, &ur.version
				case "orders":
					serve = (&Order{repo: or, jwtRepo: jwt, taxRate: .05}).UpdateOrder
					body = fmt.Sprintf(`{"ID":2%s,"ownerid":1,"items":[{"productid":1,"quantity":1}],"paymentinfo":{"cash":true}}`, field)
					called, captured = &or.called, &or.version
				}
				req := httptest.NewRequest("PUT", "/"+resource, strings.NewReader(body))
				req.Header.Set("Content-Type", "application/json")
				req.Header.Set("Authorization", "Bearer test")
				response := httptest.NewRecorder()
				serve(response, req)
				var result struct {
					Error struct {
						Code    int
						Kind    string
						Message string
					}
				}
				if err := json.Unmarshal(response.Body.Bytes(), &result); err != nil {
					t.Fatal(err)
				}
				if version == "1" {
					if response.Code != 409 || result.Error.Code != 409 || result.Error.Kind != "edit_conflict" || result.Error.Message == "" || !*called || *captured != 1 {
						t.Fatalf("incorrect conflict contract: %d %s", response.Code, response.Body.String())
					}
				} else if response.Code != 400 || *called || result.Error.Kind != "" {
					t.Fatalf("invalid version reached repository: %d %s", response.Code, response.Body.String())
				}
			})
		}
	}
}

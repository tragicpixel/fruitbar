package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/tragicpixel/fruitbar/pkg/models"
	"github.com/tragicpixel/fruitbar/pkg/repository"
	jwtrepo "github.com/tragicpixel/fruitbar/pkg/repository/jwt"
)

type accountHandlerRepo struct {
	repository.User
	called bool
	scope  *uint
	seek   *repository.PageSeekOptions
}

func (r *accountHandlerRepo) LookupAccounts(_ context.Context, seek *repository.PageSeekOptions, accountID *uint) ([]models.AccountOption, int64, error) {
	r.called, r.seek, r.scope = true, seek, accountID
	return []models.AccountOption{}, 0, nil
}

func TestAccountLookupRejectsInvalidRequestsBeforeQuerying(t *testing.T) {
	for _, tc := range []struct {
		name, query, role string
		status            int
	}{
		{"customer cannot request another account", "?id=2", "customer", 403},
		{"zero id", "?id=0", "admin", 400},
		{"oversize id", "?id=9223372036854775808", "admin", 400},
		{"repeated id", "?id=1&id=2", "admin", 400},
		{"id with search", "?id=1&q=admin", "admin", 400},
		{"zero page size", "?limit=0", "employee", 400},
		{"oversize page", "?limit=51", "employee", 400},
		{"negative offset", "?offset=-1", "employee", 400},
		{"repeated search", "?q=one&q=two", "employee", 400},
		{"role filter is unavailable", "?role=admin", "customer", 400},
		{"owner cannot replace customer scope", "?owner_id=2", "customer", 400},
		{"caller cannot choose sorting", "?sort=role", "employee", 400},
		{"legacy cursor is unavailable", "?after_id=0", "employee", 400},
		{"invalid unicode", "?q=%FF", "employee", 400},
		{"null search", "?q=%00", "employee", 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &accountHandlerRepo{}
			h := &User{repo: repo, jwtRepo: jwtrepo.NewJWTRepository()}
			response := httptest.NewRecorder()
			h.GetAccounts(response, userTestRequest(t, http.MethodGet, "/users/accounts"+tc.query, "", tc.role))
			if response.Code != tc.status || repo.called {
				t.Fatalf("invalid request reached lookup or returned wrong status: %d %s", response.Code, response.Body.String())
			}
		})
	}
	t.Run("missing token", func(t *testing.T) {
		repo := &accountHandlerRepo{}
		h := &User{repo: repo, jwtRepo: jwtrepo.NewJWTRepository()}
		response := httptest.NewRecorder()
		h.GetAccounts(response, httptest.NewRequest(http.MethodGet, "/users/accounts", nil))
		if response.Code != http.StatusUnauthorized || repo.called {
			t.Fatal("unauthenticated request reached account lookup")
		}
	})
}

func TestAccountLookupScopesCustomerBeforeSearchAndPagination(t *testing.T) {
	for _, role := range []string{"customer", "employee", "admin"} {
		t.Run(role, func(t *testing.T) {
			repo := &accountHandlerRepo{}
			h := &User{repo: repo, jwtRepo: jwtrepo.NewJWTRepository()}
			response := httptest.NewRecorder()
			h.GetAccounts(response, userTestRequest(t, http.MethodGet, "/users/accounts?q=other&limit=1&offset=2", "", role))
			if response.Code != http.StatusOK || !repo.called || repo.seek.Search != "other" || repo.seek.Offset != 2 || repo.seek.RecordLimit != 1 || repo.seek.Sort != "name" || repo.seek.Order != "asc" {
				t.Fatalf("account lookup options were not preserved: %d %s", response.Code, response.Body.String())
			}
			if role == "customer" {
				if repo.scope == nil || *repo.scope != 1 {
					t.Fatal("customer query omitted its immutable account scope")
				}
			} else if repo.scope != nil {
				t.Fatal("staff lookup unexpectedly restricted account roles or IDs")
			}
		})
	}
}

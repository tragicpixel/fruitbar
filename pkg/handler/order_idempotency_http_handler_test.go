package handler

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tragicpixel/fruitbar/pkg/models"
	"github.com/tragicpixel/fruitbar/pkg/repository"
	"gorm.io/gorm"
)

type orderCreationRepo struct {
	repository.Order
	ctx      context.Context
	actor    uint
	key      string
	customer bool
	legacy   bool
	input    *models.Order
	err      error
}

func (repo *orderCreationRepo) CreateIdempotent(ctx context.Context, order *models.Order, actor uint, key string, customer bool) (*models.Order, error) {
	repo.ctx, repo.input, repo.actor, repo.key, repo.customer = ctx, order, actor, key, customer
	return &models.Order{Model: gorm.Model{ID: 70}, Version: 3, OwnerID: order.OwnerID}, repo.err
}

func (repo *orderCreationRepo) Create(ctx context.Context, order *models.Order) (uint, []uint, error) {
	repo.ctx, repo.input, repo.legacy = ctx, order, true
	order.ID = 71
	return order.ID, nil, repo.err
}

func TestOrderCreationKeyValidationAndActorScope(t *testing.T) {
	t.Setenv("FRUITBAR_JWT_SECRET", strings.Repeat("s", 32))
	for _, tc := range []struct {
		name, role string
		keys       []string
		owner      string
		status     int
	}{
		{"legacy client", "employee", nil, `"ownerid":9,`, 201},
		{"staff acting for account", "employee", []string{"50c29257-3333-4444-9999-bb871f9509ea"}, `"ownerid":9,`, 201},
		{"customer default owner", "customer", []string{"customer-submission"}, "", 201},
		{"customer cannot choose someone else", "customer", []string{"customer-submission"}, `"ownerid":9,`, 403},
		{"empty", "employee", []string{""}, "", 400},
		{"multiple headers", "employee", []string{"first", "second"}, "", 400},
		{"joined headers", "employee", []string{"first,second"}, "", 400},
		{"spaces", "employee", []string{"bad key"}, "", 400},
		{"oversized", "employee", []string{strings.Repeat("k", 129)}, "", 400},
		{"non ASCII", "employee", []string{"café"}, "", 400},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &orderCreationRepo{}
			h := &Order{repo: repo, taxRate: .05, jwtRepo: &orderTestJWT{claims: models.JwtClaim{UserID: 4, UserRole: tc.role}}}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			req := httptest.NewRequest(http.MethodPost, "/orders", strings.NewReader(`{`+tc.owner+`"items":[{"productid":2,"quantity":1}],"paymentinfo":{"cash":true}}`)).WithContext(ctx)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer test")
			for _, key := range tc.keys {
				req.Header.Add("Idempotency-Key", key)
			}
			response := httptest.NewRecorder()
			h.CreateOrder(response, req)
			if response.Code != tc.status {
				t.Fatalf("status=%d, want %d: %s", response.Code, tc.status, response.Body.String())
			}
			if tc.status != http.StatusCreated {
				if repo.ctx != nil {
					t.Fatal("rejected creation reached the repository")
				}
				return
			}
			if repo.ctx != ctx || repo.input.TaxRate != .05 {
				t.Fatal("creation lost request context or server tax")
			}
			if len(tc.keys) == 0 {
				if !repo.legacy {
					t.Fatal("legacy client no longer supported")
				}
				return
			}
			if repo.legacy || repo.actor != 4 || repo.key != tc.keys[0] || repo.customer != (tc.role == "customer") {
				t.Fatal("creation key was not scoped to the authenticated actor")
			}
			if tc.role == "customer" && repo.input.OwnerID != 4 {
				t.Fatal("default owner was not normalized before idempotency")
			}
			var body struct{ Data []models.Order }
			if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || len(body.Data) != 1 || body.Data[0].ID != 70 || body.Data[0].Version != 3 {
				t.Fatal("creation did not return the repository's current saved order")
			}
		})
	}
}

func TestOrderCreationConflictsAreDistinctFromEditConflicts(t *testing.T) {
	for _, tc := range []struct {
		err    error
		kind   string
		status int
	}{
		{repository.ErrIdempotencyConflict, "idempotency_conflict", 409},
		{repository.ErrIdempotencyUnavailable, "idempotency_unavailable", 409},
		{errors.Join(repository.ErrIdempotencyConflict, context.DeadlineExceeded), "timeout", 504},
	} {
		response := httptest.NewRecorder()
		(&Order{}).writeError(response, httptest.NewRequest(http.MethodPost, "/orders", nil), tc.err)
		var body struct {
			Error struct{ Kind string }
		}
		if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil || response.Code != tc.status || body.Error.Kind != tc.kind {
			t.Fatalf("incorrect creation error response: %d %s", response.Code, response.Body.String())
		}
	}
}

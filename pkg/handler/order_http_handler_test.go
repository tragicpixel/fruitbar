package handler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tragicpixel/fruitbar/pkg/models"
	"github.com/tragicpixel/fruitbar/pkg/repository"
	productrepo "github.com/tragicpixel/fruitbar/pkg/repository/product"
	"gorm.io/gorm"
)

type orderTestJWT struct {
	repository.Jwt
	claims models.JwtClaim
}

func (j *orderTestJWT) ValidateToken(_ *models.JwtWrapper, _ string) (*models.JwtClaim, error) {
	return &j.claims, nil
}

type orderTestRepo struct {
	repository.Order
	saved   *models.Order
	wrote   bool
	taxRate float64
	scope   []uint
}

func (r *orderTestRepo) GetByID(_ context.Context, _ uint) (*models.Order, error) {
	return r.saved, nil
}
func (r *orderTestRepo) Update(_ context.Context, o *models.Order, _ []string, ownerID ...uint) (*models.Order, error) {
	r.wrote = true
	r.taxRate = o.TaxRate
	r.scope = ownerID
	return r.saved, nil
}

func TestOrderUpdateChecksPersistedOwnershipAndRejectsComputedFields(t *testing.T) {
	t.Setenv("FRUITBAR_JWT_SECRET", strings.Repeat("s", 32))
	for _, tc := range []struct {
		name, body  string
		storedOwner uint
		want        int
	}{
		{"forged owner", `{"ID":5,"version":1,"ownerid":1,"items":[{"productid":2,"quantity":1}],"paymentinfo":{"cash":true}}`, 2, http.StatusForbidden},
		{"client total", `{"ID":5,"version":1,"ownerid":1,"total":0,"items":[{"productid":2,"quantity":1}],"paymentinfo":{"cash":true}}`, 1, http.StatusBadRequest},
		{"null item", `{"ID":5,"version":1,"ownerid":1,"items":[null],"paymentinfo":{"cash":true}}`, 1, http.StatusBadRequest},
		{"card details", `{"ID":5,"version":1,"ownerid":1,"items":[{"productid":2,"quantity":1}],"paymentinfo":{"cash":false,"cardinfo":{"cvv":"123"}}}`, 1, http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo := &orderTestRepo{saved: &models.Order{Model: gorm.Model{ID: 5}, OwnerID: tc.storedOwner}}
			h := &Order{repo: repo, taxRate: .05, jwtRepo: &orderTestJWT{claims: models.JwtClaim{UserID: 1, UserRole: "customer"}}}
			req := httptest.NewRequest(http.MethodPut, "/orders", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Authorization", "Bearer test")
			response := httptest.NewRecorder()
			h.UpdateOrder(response, req)
			if response.Code != tc.want || repo.wrote {
				t.Fatalf("status=%d, wrote=%v, body=%s", response.Code, repo.wrote, response.Body.String())
			}
		})
	}
}

func TestOrderUpdatePassesServerTaxAndOwnerScope(t *testing.T) {
	t.Setenv("FRUITBAR_JWT_SECRET", strings.Repeat("s", 32))
	repo := &orderTestRepo{saved: &models.Order{Model: gorm.Model{ID: 5}, OwnerID: 1}}
	h := &Order{repo: repo, taxRate: .0725, jwtRepo: &orderTestJWT{claims: models.JwtClaim{UserID: 1, UserRole: "customer"}}}
	req := httptest.NewRequest(http.MethodPut, "/orders?fields=paymentinfo", strings.NewReader(`{"ID":5,"version":1,"paymentinfo":{"cash":false}}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer test")
	response := httptest.NewRecorder()
	h.UpdateOrder(response, req)
	if response.Code != http.StatusOK || !repo.wrote || repo.taxRate != .0725 || len(repo.scope) != 1 || repo.scope[0] != 1 {
		t.Fatalf("status=%d, repo=%+v, body=%s", response.Code, repo, response.Body.String())
	}
}

type productInUseRepo struct{ repository.Product }

func (*productInUseRepo) Delete(context.Context, uint, int64) error { return productrepo.ErrInUse }
func TestProductInUseReturnsConflict(t *testing.T) {
	t.Setenv("FRUITBAR_JWT_SECRET", strings.Repeat("s", 32))
	h := &Product{repo: &productInUseRepo{}, jwtRepo: &orderTestJWT{claims: models.JwtClaim{UserID: 1, UserRole: "admin"}}}
	req := httptest.NewRequest(http.MethodDelete, "/products?id=2&version=1", nil)
	req.Header.Set("Authorization", "Bearer test")
	response := httptest.NewRecorder()
	h.DeleteProduct(response, req)
	if response.Code != http.StatusConflict || strings.Contains(response.Body.String(), "edit_conflict") {
		t.Fatalf("status=%d, body=%s", response.Code, response.Body.String())
	}
}

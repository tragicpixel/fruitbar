package integration_test

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/tragicpixel/fruitbar/pkg/models"
	orderrepo "github.com/tragicpixel/fruitbar/pkg/repository/order"
	"github.com/tragicpixel/fruitbar/pkg/repository/testdb"
	userrepo "github.com/tragicpixel/fruitbar/pkg/repository/user"
)

func TestOrderListAccountNamesPreserveCustomerScopeAndPrivacy(t *testing.T) {
	db := testdb.Open(t)
	t.Setenv("FRUITBAR_JWT_SECRET", strings.Repeat("account-name-secret-", 2))
	users := userrepo.NewPostgresUserRepo(db)
	accounts := []models.User{{Name: "admin", Role: "admin"}, {Name: "employee", Role: "employee"}, {Name: "customer", Role: "customer"}, {Name: "other customer", Role: "customer"}}
	if err := users.HashPassword(&accounts[0], testPassword); err != nil {
		t.Fatal(err)
	}
	for i := range accounts {
		accounts[i].Password = accounts[0].Password
		if _, err := users.Create(context.Background(), &accounts[i]); err != nil {
			t.Fatal(err)
		}
	}
	product := models.Product{Name: "Account projection apple", Price: 1.25}
	if err := db.Create(&product).Error; err != nil {
		t.Fatal(err)
	}
	orders := orderrepo.NewPostgresOrderRepo(db)
	var ids []uint
	for _, owner := range []uint{accounts[2].ID, accounts[3].ID, accounts[2].ID} {
		order := &models.Order{OwnerID: owner, TaxRate: .05, Items: []*models.Item{{ProductID: product.ID, Quantity: 1}}}
		id, _, err := orders.Create(context.Background(), order)
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, id)
	}
	router := apiRouter(db)
	admin, employee, customer := login(t, router, "admin"), login(t, router, "employee"), login(t, router, "customer")
	// Order fields retain their normal metadata; owner enrichment adds precisely
	// one name, without embedding an account or exposing its role or timestamps.
	allowedFields := map[string]bool{"ID": true, "CreatedAt": true, "UpdatedAt": true, "DeletedAt": true, "version": true, "ownerid": true, "ownername": true, "items": true, "paymentinfo": true, "taxrate": true, "subtotal": true, "tax": true, "total": true}
	for _, token := range []string{admin, employee} {
		response := callAPI(t, router, http.MethodGet, "/orders?sort=id&order=asc&limit=2", token, "", http.StatusOK)
		page := responseData[models.Order](t, response)
		if len(page) != 2 || page[0].OwnerName != accounts[2].Name || page[1].OwnerName != accounts[3].Name || response.Header().Get("Content-Range") != fmt.Sprintf("orders=%d-%d/3", ids[0], ids[1]) {
			t.Fatalf("staff list lost account names or pagination: %s", response.Body.String())
		}
		for _, record := range responseData[map[string]any](t, response) {
			for field := range record {
				if !allowedFields[field] {
					t.Fatalf("list exposed an unexpected account field: %s", field)
				}
			}
		}
		if strings.Contains(response.Body.String(), `"role"`) || strings.Contains(response.Body.String(), `"password"`) {
			t.Fatal("list exposed private account fields")
		}
	}
	response := callAPI(t, router, http.MethodGet, "/orders?sort=id&order=asc&limit=1&offset=1", customer, "", http.StatusOK)
	page := responseData[models.Order](t, response)
	if len(page) != 1 || page[0].ID != ids[2] || page[0].OwnerID != accounts[2].ID || page[0].OwnerName != accounts[2].Name || response.Header().Get("Content-Range") != fmt.Sprintf("orders=%d-%d/2", ids[2], ids[2]) || strings.Contains(response.Body.String(), accounts[3].Name) {
		t.Fatalf("customer list leaked another account or paged before scoping: %s", response.Body.String())
	}
	callAPI(t, router, http.MethodGet, fmt.Sprintf("/orders?owner_id=%d", accounts[3].ID), customer, "", http.StatusForbidden)
	callAPI(t, router, http.MethodPost, "/orders", customer, fmt.Sprintf(`{"ownername":"forged account","items":[{"productid":%d,"quantity":1}],"paymentinfo":{"cash":true}}`, product.ID), http.StatusBadRequest)
}

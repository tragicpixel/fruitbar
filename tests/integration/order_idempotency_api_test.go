package integration_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tragicpixel/fruitbar/pkg/models"
	"github.com/tragicpixel/fruitbar/pkg/repository/testdb"
	userrepo "github.com/tragicpixel/fruitbar/pkg/repository/user"
)

func TestOrderCreationRetriesThroughAuthenticatedAPI(t *testing.T) {
	db := testdb.Open(t)
	t.Setenv("FRUITBAR_JWT_SECRET", strings.Repeat("order-retry-secret-", 2))
	users := userrepo.NewPostgresUserRepo(db)
	accounts := []models.User{{Name: "admin", Role: "admin"}, {Name: "customer", Role: "customer"}}
	if err := users.HashPassword(&accounts[0], testPassword); err != nil {
		t.Fatal(err)
	}
	accounts[1].Password = accounts[0].Password
	for i := range accounts {
		if _, err := users.Create(context.Background(), &accounts[i]); err != nil {
			t.Fatal(err)
		}
	}
	product := models.Product{Name: "Idempotent apple", Price: 1.25}
	if err := db.Create(&product).Error; err != nil {
		t.Fatal(err)
	}
	router := apiRouter(db)
	admin, customer := login(t, router, "admin"), login(t, router, "customer")
	body := fmt.Sprintf(`{"ownerid":%d,"items":[{"productid":%d,"quantity":2}],"paymentinfo":{"cash":true}}`, accounts[1].ID, product.ID)
	create := func(token, payload string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(http.MethodPost, "/orders", strings.NewReader(payload))
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", "retry-the-original-submission")
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		if response.Code != want {
			t.Fatalf("create status=%d, want %d: %s", response.Code, want, response.Body.String())
		}
		return response
	}
	first := responseData[models.Order](t, create(admin, body, http.StatusCreated))[0]
	replayed := responseData[models.Order](t, create(admin, body, http.StatusCreated))[0]
	if first.ID == 0 || replayed.ID != first.ID || replayed.Version != first.Version || replayed.Total != 2.63 || len(replayed.Items) != 1 || replayed.Items[0].ID != first.Items[0].ID {
		t.Fatal("retry did not recover the original saved order")
	}
	changed := create(admin, strings.Replace(body, `"quantity":2`, `"quantity":3`, 1), http.StatusConflict)
	if !strings.Contains(changed.Body.String(), `"kind":"idempotency_conflict"`) {
		t.Fatal("changed submission was not reported as an idempotency conflict")
	}
	// Staff choosing the same owner must not claim that owner's key namespace.
	separate := responseData[models.Order](t, create(customer, body, http.StatusCreated))[0]
	if separate.ID == first.ID {
		t.Fatal("idempotency key was scoped to selected owner instead of signed-in account")
	}
	var count int64
	if err := db.Model(&models.Order{}).Count(&count).Error; err != nil || count != 2 {
		t.Fatalf("unexpected number of created orders: %d, %v", count, err)
	}
	callAPI(t, router, http.MethodDelete, fmt.Sprintf("/orders?id=%d&version=%d", first.ID, first.Version), admin, "", http.StatusOK)
	deleted := create(admin, body, http.StatusConflict)
	if !strings.Contains(deleted.Body.String(), `"kind":"idempotency_unavailable"`) {
		t.Fatal("retry after deletion must not recreate the order")
	}
	if err := db.Model(&models.Order{}).Count(&count).Error; err != nil || count != 1 {
		t.Fatalf("retry resurrected a deleted order: %d, %v", count, err)
	}
	preflight := httptest.NewRecorder()
	router.ServeHTTP(preflight, httptest.NewRequest(http.MethodOptions, "/orders", nil))
	if !strings.Contains(preflight.Header().Get("Access-Control-Allow-Headers"), "Idempotency-Key") {
		t.Fatal("preflight does not allow order creation keys")
	}
}

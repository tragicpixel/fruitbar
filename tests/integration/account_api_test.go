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

func TestAccountLookupPermissionsProjectionAndPagination(t *testing.T) {
	db := testdb.Open(t)
	t.Setenv("FRUITBAR_JWT_SECRET", strings.Repeat("account-lookup-secret-", 2))
	t.Setenv("FRUITBAR_JWT_EXPIRATION_HOURS", "1")
	repo := userrepo.NewPostgresUserRepo(db)
	accounts := []models.User{
		{Name: "alpha-admin", Role: "admin"},
		{Name: "bravo-employee", Role: "employee"},
		{Name: "case%_!literal", Role: "customer"},
		{Name: "delta-customer", Role: "customer"},
		{Name: "echo-customer", Role: "customer"},
	}
	if err := repo.HashPassword(&accounts[0], testPassword); err != nil {
		t.Fatal(err)
	}
	for i := range accounts {
		accounts[i].Password = accounts[0].Password
		if _, err := repo.Create(context.Background(), &accounts[i]); err != nil {
			t.Fatal(err)
		}
	}
	router := apiRouter(db)
	admin := login(t, router, accounts[0].Name)
	employee := login(t, router, accounts[1].Name)
	customer := login(t, router, accounts[3].Name)
	otherCustomer := login(t, router, accounts[4].Name)

	assertAccounts := func(path, token string, wantNames []string, wantCount int) {
		t.Helper()
		response := callAPI(t, router, http.MethodGet, path, token, "", http.StatusOK)
		data := responseData[map[string]any](t, response)
		if len(data) != len(wantNames) {
			t.Fatalf("%s: got %d accounts, want %d: %s", path, len(data), len(wantNames), response.Body.String())
		}
		for i, account := range data {
			id, validID := account["ID"].(float64)
			if len(account) != 2 || !validID || id < 1 || account["name"] != wantNames[i] {
				t.Fatalf("%s: account projection/order mismatch: %#v", path, account)
			}
		}
		if wantCount >= 0 {
			start, end := 0, 0
			if len(data) > 0 {
				start, end = int(data[0]["ID"].(float64)), int(data[len(data)-1]["ID"].(float64))
			}
			wantRange := fmt.Sprintf("accounts=%d-%d/%d", start, end, wantCount)
			if response.Header().Get("Content-Range") != wantRange {
				t.Fatalf("%s: wrong count/scope: %s, want %s", path, response.Header().Get("Content-Range"), wantRange)
			}
		} else if response.Header().Get("Content-Range") != "" {
			t.Fatal("single-account lookup should not include a list range")
		}
	}

	callAPI(t, router, http.MethodGet, "/users/accounts", "", "", http.StatusUnauthorized)
	callAPI(t, router, http.MethodGet, "/users/accounts", "invalid-token", "", http.StatusUnauthorized)
	for _, token := range []string{admin, employee} {
		assertAccounts("/users/accounts?limit=2", token, []string{"alpha-admin", "bravo-employee"}, 5)
		assertAccounts("/users/accounts?limit=2&offset=2", token, []string{"case%_!literal", "delta-customer"}, 5)
		assertAccounts("/users/accounts?limit=2&offset=5", token, nil, 5)
		assertAccounts("/users/accounts?q=CUSTOMER&limit=1&offset=1", token, []string{"echo-customer"}, 2)
		assertAccounts("/users/accounts?q=CASE%25_%21", token, []string{"case%_!literal"}, 1)
		assertAccounts(fmt.Sprintf("/users/accounts?id=%d", accounts[0].ID), token, []string{"alpha-admin"}, -1)
		callAPI(t, router, http.MethodGet, "/users/accounts?id=999999", token, "", http.StatusNotFound)
	}
	assertAccounts("/users/accounts", customer, []string{"delta-customer"}, 1)
	assertAccounts("/users/accounts?q=CUSTOMER", customer, []string{"delta-customer"}, 1)
	assertAccounts("/users/accounts?q=alpha", customer, nil, 0)
	assertAccounts("/users/accounts?limit=1&offset=1", customer, nil, 1)
	assertAccounts(fmt.Sprintf("/users/accounts?id=%d", accounts[3].ID), customer, []string{"delta-customer"}, -1)
	callAPI(t, router, http.MethodGet, fmt.Sprintf("/users/accounts?id=%d", accounts[0].ID), customer, "", http.StatusForbidden)
	callAPI(t, router, http.MethodGet, "/users/accounts?id=999999", customer, "", http.StatusForbidden)
	for _, query := range []string{"?limit=51", "?offset=-1", "?id=1&q=alpha", "?id=1&id=2", "?role=admin", "?q=x&q=y"} {
		callAPI(t, router, http.MethodGet, "/users/accounts"+query, employee, "", http.StatusBadRequest)
	}
	// The lookup grants no additional user-administration access.
	callAPI(t, router, http.MethodGet, "/users", employee, "", http.StatusForbidden)
	callAPI(t, router, http.MethodGet, "/users", customer, "", http.StatusForbidden)
	callAPI(t, router, http.MethodPost, "/users", employee, `{"name":"forbidden","role":"customer","password":"ValidPass1!"}`, http.StatusForbidden)

	preflight := httptest.NewRecorder()
	router.ServeHTTP(preflight, httptest.NewRequest(http.MethodOptions, "/users/accounts", nil))
	if preflight.Code != http.StatusOK || !strings.Contains(preflight.Header().Get("Access-Control-Allow-Methods"), http.MethodGet) {
		t.Fatal("account lookup preflight failed")
	}
	// Existing token revocation still applies to this newly exposed route.
	if err := db.Model(&models.User{}).Where("id = ?", accounts[1].ID).Update("role", "customer").Error; err != nil {
		t.Fatal(err)
	}
	callAPI(t, router, http.MethodGet, "/users/accounts", employee, "", http.StatusUnauthorized)
	if err := db.Unscoped().Delete(&accounts[4]).Error; err != nil {
		t.Fatal(err)
	}
	callAPI(t, router, http.MethodGet, "/users/accounts", otherCustomer, "", http.StatusUnauthorized)
}

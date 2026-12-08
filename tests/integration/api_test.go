package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/tragicpixel/fruitbar/pkg/driver"
	"github.com/tragicpixel/fruitbar/pkg/handler"
	"github.com/tragicpixel/fruitbar/pkg/models"
	"github.com/tragicpixel/fruitbar/pkg/repository/testdb"
	userrepo "github.com/tragicpixel/fruitbar/pkg/repository/user"
	"github.com/tragicpixel/fruitbar/pkg/service"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"
)

const testPassword = "IntegrationPass1!"

// Exercise the actual routers, authorization middleware, handlers, and PostgreSQL
// repositories while keeping each test inside the helper's isolated schema.
func apiRouter(db *gorm.DB) http.Handler {
	connection := &driver.DB{Postgres: db}
	users := &service.UsersService{DB: connection, Handler: handler.NewUserHandler(connection)}
	products := &service.ProductsService{DB: connection, Handler: handler.NewProductHandler(connection), UserHandler: handler.NewUserHandler(connection)}
	orders := &service.OrdersService{DB: connection, Handler: handler.NewOrderHandler(connection, 0.05), UserHandler: handler.NewUserHandler(connection)}
	users.Router = users.NewUsersServiceRouter(connection)
	products.Router = products.NewProductsServiceRouter(connection)
	orders.Router = orders.NewOrdersServiceRouter(connection)
	router := http.NewServeMux()
	router.Handle("/users", users.Router)
	router.Handle("/users/", users.Router)
	router.Handle("/products", products.Router)
	router.Handle("/products/", products.Router)
	router.Handle("/orders", orders.Router)
	router.Handle("/orders/", orders.Router)
	return router
}

func callAPI(t *testing.T, router http.Handler, method, path, token, body string, wantStatus int) *httptest.ResponseRecorder {
	t.Helper()
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if body != "" {
		request.Header.Set("Content-Type", "application/json")
	}
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	result := httptest.NewRecorder()
	router.ServeHTTP(result, request)
	if result.Code != wantStatus {
		t.Fatalf("%s %s: want %d, got %d: %s", method, path, wantStatus, result.Code, result.Body.String())
	}
	if result.Result().Header.Get("Content-Type") != "application/json" {
		t.Fatalf("%s %s: missing JSON Content-Type", method, path)
	}
	if !json.Valid(result.Body.Bytes()) {
		t.Fatalf("%s %s: invalid JSON: %s", method, path, result.Body.String())
	}
	if strings.Contains(result.Body.String(), testPassword) || strings.Contains(result.Body.String(), "$2a$") || strings.Contains(result.Body.String(), "$2b$") {
		t.Fatalf("%s %s leaked credentials", method, path)
	}
	return result
}

func responseData[T any](t *testing.T, result *httptest.ResponseRecorder) []T {
	t.Helper()
	var response struct {
		Data []T `json:"data"`
	}
	if err := json.Unmarshal(result.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	return response.Data
}

func login(t *testing.T, router http.Handler, name string) string {
	t.Helper()
	result := callAPI(t, router, http.MethodPost, "/users/login", "", fmt.Sprintf(`{"name":%q,"password":%q}`, name, testPassword), http.StatusOK)
	var response struct {
		Token string `json:"token"`
	}
	if err := json.Unmarshal(result.Body.Bytes(), &response); err != nil {
		t.Fatal(err)
	}
	if response.Token == "" {
		t.Fatal("login returned an empty token")
	}
	return response.Token
}

func TestAPICRUDLifecycleAndPermissions(t *testing.T) {
	db := testdb.Open(t)
	t.Setenv("FRUITBAR_JWT_SECRET", strings.Repeat("integration-only-secret-", 2))
	t.Setenv("FRUITBAR_JWT_EXPIRATION_HOURS", "1")
	repo := userrepo.NewPostgresUserRepo(db)
	accounts := []models.User{
		{Name: "admin", Role: "admin"}, {Name: "employee", Role: "employee"},
		{Name: "customer-one", Role: "customer"}, {Name: "customer-two", Role: "customer"},
	}
	for i := range accounts {
		if err := repo.HashPassword(&accounts[i], testPassword); err != nil {
			t.Fatal(err)
		}
		if _, err := repo.Create(context.Background(), &accounts[i]); err != nil {
			t.Fatal(err)
		}
	}
	router := apiRouter(db)
	for _, path := range []string{"/users/health", "/products/health", "/orders/health"} {
		result := callAPI(t, router, "GET", path, "", "", 200)
		if !strings.Contains(result.Body.String(), `"ok":true`) {
			t.Fatalf("%s was not ready", path)
		}
	}
	admin := login(t, router, "admin")
	employee := login(t, router, "employee")
	customer := login(t, router, "customer-one")
	otherCustomer := login(t, router, "customer-two")
	callAPI(t, router, "POST", "/users/login", "", `{"name":"admin","password":"wrong"}`, 401)
	callAPI(t, router, "GET", "/products", "", "", 401)
	callAPI(t, router, "GET", "/users", customer, "", 403)
	callAPI(t, router, "GET", "/users", employee, "", 403)
	callAPI(t, router, "POST", "/products", employee, `{"name":"Apple","symbol":"A","price":1.25,"numInStock":10}`, 403)
	callAPI(t, router, "DELETE", fmt.Sprintf("/users?id=%d", accounts[0].ID), admin, "", 403)

	productResponse := callAPI(t, router, "POST", "/products", admin, `{"version":55,"name":"Apple","symbol":"A","price":1.25,"numInStock":10}`, 201)
	products := responseData[models.Product](t, productResponse)
	if len(products) != 1 || products[0].ID == 0 || products[0].Version != 1 {
		t.Fatal("create product returned no ID")
	}
	productID := products[0].ID
	productPath := fmt.Sprintf("/products?id=%d", productID)
	zeroResponse := callAPI(t, router, "PUT", "/products", admin, fmt.Sprintf(`{"ID":%d,"version":1,"name":"Apple","symbol":"A","price":1.25,"numInStock":0}`, productID), 200)
	if responseData[models.Product](t, zeroResponse)[0].NumInStock != 0 || responseData[models.Product](t, zeroResponse)[0].Version != 2 {
		t.Fatal("full product update did not save zero stock")
	}
	assertEditConflict(t, callAPI(t, router, "PUT", "/products?fields=numInStock", admin, fmt.Sprintf(`{"ID":%d,"version":1,"numInStock":99}`, productID), 409))
	persistedProduct := responseData[models.Product](t, callAPI(t, router, "GET", productPath, customer, "", 200))[0]
	if persistedProduct.NumInStock != 0 {
		t.Fatal("zero stock was not persisted")
	}
	callAPI(t, router, "PUT", "/products?fields=numInStock", admin, fmt.Sprintf(`{"ID":%d,"version":2,"numInStock":10}`, productID), 200)
	callAPI(t, router, "PUT", "/products?fields=unknown", admin, fmt.Sprintf(`{"ID":%d,"version":3}`, productID), 400)
	callAPI(t, router, "PUT", "/products?fields=version", admin, fmt.Sprintf(`{"ID":%d,"version":3}`, productID), 400)
	callAPI(t, router, "GET", "/products?limit=0", admin, "", 400)
	callAPI(t, router, "POST", "/products", admin, `{"name":`, 400)

	userResponse := callAPI(t, router, "POST", "/users", admin, fmt.Sprintf(`{"version":55,"name":"new-customer","password":%q,"role":"customer"}`, testPassword), 201)
	if strings.Contains(userResponse.Body.String(), `"password"`) {
		t.Fatal("user create included password field")
	}
	users := responseData[models.User](t, userResponse)
	if len(users) != 1 || users[0].ID == 0 || users[0].CreatedAt.IsZero() || users[0].Version != 1 {
		t.Fatal("user create did not return persisted data")
	}
	newUserID := users[0].ID
	newUserPath := fmt.Sprintf("/users?id=%d", newUserID)
	callAPI(t, router, "PUT", "/users", admin, fmt.Sprintf(`{"id":%d,"version":1,"name":"renamed-customer","role":"customer","password":""}`, newUserID), 200)
	assertEditConflict(t, callAPI(t, router, "PUT", "/users", admin, fmt.Sprintf(`{"id":%d,"version":1,"name":"stale-customer","role":"admin","password":"RejectedPass3!"}`, newUserID), 409))
	login(t, router, "renamed-customer") // Blank update must retain the previous password hash.
	userRead := callAPI(t, router, "GET", newUserPath, admin, "", 200)
	if responseData[models.User](t, userRead)[0].Name != "renamed-customer" || responseData[models.User](t, userRead)[0].Version != 2 || strings.Contains(userRead.Body.String(), `"password"`) {
		t.Fatal("incorrect user read response")
	}
	callAPI(t, router, "POST", "/users", admin, fmt.Sprintf(`{"name":"renamed-customer","password":%q,"role":"customer"}`, testPassword), 409)
	callAPI(t, router, "PUT", "/users?fields=id", admin, fmt.Sprintf(`{"id":%d,"version":2}`, newUserID), 400)
	assertEditConflict(t, callAPI(t, router, "DELETE", newUserPath+"&version=1", admin, "", 409))
	callAPI(t, router, "DELETE", newUserPath+"&version=2", admin, "", 200)
	callAPI(t, router, "GET", newUserPath, admin, "", 404)

	orderResponse := callAPI(t, router, "POST", "/orders", customer, fmt.Sprintf(`{"version":55,"items":[{"productid":%d,"quantity":2}],"paymentinfo":{"cash":true}}`, productID), 201)
	orders := responseData[models.Order](t, orderResponse)
	if len(orders) != 1 || orders[0].ID == 0 || orders[0].OwnerID != accounts[2].ID || orders[0].Version != 1 {
		t.Fatal("order owner/ID not persisted")
	}
	orderID := orders[0].ID
	orderPath := fmt.Sprintf("/orders?id=%d", orderID)
	if orders[0].Subtotal != 2.5 || orders[0].Tax != 0.13 || orders[0].Total != 2.63 || len(orders[0].Items) != 1 || orders[0].Items[0].UnitPrice != 1.25 {
		t.Fatalf("incorrect server order pricing: %+v", orders[0])
	}
	callAPI(t, router, "GET", orderPath, otherCustomer, "", 403)
	callAPI(t, router, "DELETE", orderPath+"&version=1", otherCustomer, "", 403)
	callAPI(t, router, "PUT", "/orders?fields=ownerid", otherCustomer, fmt.Sprintf(`{"ID":%d,"version":1,"ownerid":%d}`, orderID, accounts[3].ID), 403)
	callAPI(t, router, "PUT", "/orders?fields=ownerid", customer, fmt.Sprintf(`{"ID":%d,"version":1,"ownerid":%d}`, orderID, accounts[3].ID), 403)
	callAPI(t, router, "POST", "/orders", otherCustomer, fmt.Sprintf(`{"ownerid":%d,"items":[{"productid":%d,"quantity":1}],"paymentinfo":{"cash":true}}`, accounts[2].ID, productID), 403)
	callAPI(t, router, "DELETE", productPath+"&version=3", admin, "", 409)
	callAPI(t, router, "DELETE", fmt.Sprintf("/users?id=%d&version=1", accounts[2].ID), admin, "", 409)

	otherList := callAPI(t, router, "GET", "/orders?limit=1", otherCustomer, "", 200)
	if len(responseData[models.Order](t, otherList)) != 0 || otherList.Header().Get("Content-Range") != "orders=0-0/0" {
		t.Fatal("customer list leaked another customer's orders or count")
	}
	ownList := callAPI(t, router, "GET", "/orders?limit=1", customer, "", 200)
	if len(responseData[models.Order](t, ownList)) != 1 || !strings.HasSuffix(ownList.Header().Get("Content-Range"), "/1") {
		t.Fatal("customer's own order missing from list")
	}
	callAPI(t, router, "GET", orderPath, employee, "", 200)

	callAPI(t, router, "PUT", "/products?fields=price", admin, fmt.Sprintf(`{"ID":%d,"version":3,"price":2}`, productID), 200)
	snapshot := responseData[models.Order](t, callAPI(t, router, "GET", orderPath, customer, "", 200))[0]
	if snapshot.Total != 2.63 || snapshot.Items[0].UnitPrice != 1.25 {
		t.Fatal("product price edit changed an existing order")
	}
	updatedResponse := callAPI(t, router, "PUT", "/orders", customer, fmt.Sprintf(`{"ID":%d,"version":1,"ownerid":%d,"items":[{"productid":%d,"quantity":3}],"paymentinfo":{"cash":true}}`, orderID, accounts[2].ID, productID), 200)
	updated := responseData[models.Order](t, updatedResponse)[0]
	if updated.Version != 2 || updated.Subtotal != 3.75 || updated.Tax != 0.19 || updated.Total != 3.94 || len(updated.Items) != 1 || updated.Items[0].Quantity != 3 {
		t.Fatalf("incorrect order update: %+v", updated)
	}
	assertEditConflict(t, callAPI(t, router, "PUT", "/orders?fields=items", customer, fmt.Sprintf(`{"ID":%d,"version":1,"items":[{"productid":%d,"quantity":99}]}`, orderID, productID), 409))
	callAPI(t, router, "PUT", "/orders?fields=version", customer, fmt.Sprintf(`{"ID":%d,"version":2}`, orderID), 400)
	callAPI(t, router, "PUT", "/orders?fields=paymentinfo", employee, fmt.Sprintf(`{"ID":%d,"version":2,"paymentinfo":{"cash":false}}`, orderID), 200)
	updated = responseData[models.Order](t, callAPI(t, router, "GET", orderPath, customer, "", 200))[0]
	if updated.PaymentInfo.Cash || updated.Total != 3.94 {
		t.Fatal("mock payment update did not persist false or changed totals")
	}
	callAPI(t, router, "PUT", "/orders?fields=items", customer, fmt.Sprintf(`{"ID":%d,"version":3,"items":[{"productid":999999,"quantity":1}]}`, orderID), 400)
	unchanged := responseData[models.Order](t, callAPI(t, router, "GET", orderPath, customer, "", 200))[0]
	if unchanged.Version != 3 || unchanged.Total != 3.94 || unchanged.Items[0].Quantity != 3 {
		t.Fatal("invalid item update partially modified order")
	}
	callAPI(t, router, "POST", "/orders", customer, `{"items":[null],"paymentinfo":{"cash":true}}`, 400)
	callAPI(t, router, "POST", "/orders", customer, fmt.Sprintf(`{"items":[{"productid":%d,"quantity":1}],"paymentinfo":{"cash":false,"cardinfo":{"number":"123"}}}`, productID), 400)
	callAPI(t, router, "POST", "/orders", customer, fmt.Sprintf(`{"items":[{"productid":%d,"quantity":1}],"paymentinfo":{"cash":true},"total":0.01}`, productID), 400)

	assertEditConflict(t, callAPI(t, router, "DELETE", orderPath+"&version=2", customer, "", 409))
	assertEditConflict(t, callAPI(t, router, "DELETE", productPath+"&version=3", admin, "", 409))
	callAPI(t, router, "DELETE", orderPath+"&version=3", customer, "", 200)
	callAPI(t, router, "GET", orderPath, customer, "", 404)
	callAPI(t, router, "DELETE", productPath+"&version=4", admin, "", 200)
	callAPI(t, router, "GET", productPath, admin, "", 404)
	callAPI(t, router, "DELETE", fmt.Sprintf("/users?id=%d&version=1", accounts[2].ID), admin, "", 200)
	callAPI(t, router, "GET", "/products", customer, "", 401) // Deleted accounts cannot keep using an issued JWT.
}

func assertEditConflict(t *testing.T, response *httptest.ResponseRecorder) {
	t.Helper()
	var body struct {
		Error struct {
			Code int
			Kind string
		}
	}
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body.Error.Code != 409 || body.Error.Kind != "edit_conflict" {
		t.Fatalf("stale edit response omitted its discriminator: %s", response.Body.String())
	}
}

func TestHealthEndpointsReportUnavailableDatabase(t *testing.T) {
	dsn := os.Getenv("FRUITBAR_TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set FRUITBAR_TEST_DATABASE_URL to run PostgreSQL integration tests")
	}
	// A separate pool prevents this failure simulation from interfering with schema cleanup.
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{Logger: logger.Default.LogMode(logger.Silent)})
	if err != nil {
		t.Fatal(err)
	}
	pool, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := pool.Close(); err != nil {
		t.Fatal(err)
	}
	router := apiRouter(db)
	for _, path := range []string{"/users/health", "/products/health", "/orders/health"} {
		result := callAPI(t, router, "GET", path, "", "", 503)
		if !strings.Contains(result.Body.String(), `"ok":false`) {
			t.Fatalf("%s reported ready with a closed database", path)
		}
	}
}

package integration_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	jwt "github.com/golang-jwt/jwt/v5"
	"github.com/tragicpixel/fruitbar/pkg/models"
	jwtrepo "github.com/tragicpixel/fruitbar/pkg/repository/jwt"
	"github.com/tragicpixel/fruitbar/pkg/repository/testdb"
	userrepo "github.com/tragicpixel/fruitbar/pkg/repository/user"
	jwtutils "github.com/tragicpixel/fruitbar/pkg/utils/jwt"
)

func loginWithPassword(t *testing.T, router http.Handler, name, password string) string {
	t.Helper()
	result := callAPI(t, router, "POST", "/users/login", "", fmt.Sprintf(`{"name":%q,"password":%q}`, name, password), 200)
	var response struct{ Token string }
	if err := json.Unmarshal(result.Body.Bytes(), &response); err != nil || response.Token == "" {
		t.Fatal("login returned no token")
	}
	return response.Token
}

func TestCredentialAndRoleChangesInvalidateEveryEarlierSession(t *testing.T) {
	db := testdb.Open(t)
	t.Setenv("FRUITBAR_JWT_SECRET", strings.Repeat("session-integration-secret-", 2))
	t.Setenv("FRUITBAR_JWT_EXPIRATION_HOURS", "1")
	repo := userrepo.NewPostgresUserRepo(db)
	accounts := []models.User{{Name: "admin", Role: "admin"}, {Name: "session-customer", Role: "customer"}}
	for index := range accounts {
		if err := repo.HashPassword(&accounts[index], testPassword); err != nil {
			t.Fatal(err)
		}
		if _, err := repo.Create(context.Background(), &accounts[index]); err != nil {
			t.Fatal(err)
		}
	}
	router := apiRouter(db)
	admin := login(t, router, "admin")
	original := login(t, router, accounts[1].Name)
	config, err := jwtutils.LoadConfig()
	if err != nil {
		t.Fatal(err)
	}
	claims, err := jwtrepo.NewJWTRepository().ValidateToken(&config, original)
	if err != nil || claims.AuthVersion != 1 {
		t.Fatal("login did not carry the stored session revision")
	}
	// A separately issued earlier session must be revoked along with the newest one.
	claims.IssuedAt = jwt.NewNumericDate(time.Now().Add(-time.Minute))
	earlier, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(config.SecretKey))
	if err != nil || earlier == original {
		t.Fatal("could not create independent earlier session")
	}
	checkSession := func(token string, status int) {
		t.Helper()
		for _, path := range []string{fmt.Sprintf("/users/accounts?id=%d", accounts[1].ID), "/products", "/orders"} {
			callAPI(t, router, "GET", path, token, "", status)
		}
	}
	checkSession(original, 200)
	checkSession(earlier, 200)
	current := accounts[1]
	update := func(path, body string) {
		t.Helper()
		response := callAPI(t, router, "PUT", path, admin, body, 200)
		if strings.Contains(strings.ToLower(response.Body.String()), "auth") || strings.Contains(response.Body.String(), "password") {
			t.Fatal("user response exposed internal authentication state")
		}
		current = responseData[models.User](t, response)[0]
	}
	update("/users", fmt.Sprintf(`{"ID":%d,"version":%d,"name":"renamed-session-customer","role":"customer","password":""}`, current.ID, current.Version))
	checkSession(original, 200)
	checkSession(earlier, 200)
	callAPI(t, router, "PUT", "/users", admin, fmt.Sprintf(`{"ID":%d,"version":1,"name":"stale","role":"admin","password":"RejectedPass3!"}`, current.ID), 409)
	callAPI(t, router, "PUT", "/users?fields=password", admin, fmt.Sprintf(`{"ID":%d,"version":%d,"password":"short"}`, current.ID, current.Version), 400)
	for _, field := range []string{"auth_version", "AuthVersion"} {
		callAPI(t, router, "PUT", "/users", admin, fmt.Sprintf(`{"ID":%d,"version":%d,%q:1}`, current.ID, current.Version, field), 400)
	}
	checkSession(original, 200)
	const replacement = "ReplacementPass2!"
	update("/users?fields=password", fmt.Sprintf(`{"ID":%d,"version":%d,"password":%q}`, current.ID, current.Version, replacement))
	checkSession(original, 401)
	checkSession(earlier, 401)
	callAPI(t, router, "POST", "/users/login", "", fmt.Sprintf(`{"name":%q,"password":%q}`, current.Name, testPassword), 401)
	afterPassword := loginWithPassword(t, router, current.Name, replacement)
	checkSession(afterPassword, 200)
	update("/users?fields=role", fmt.Sprintf(`{"ID":%d,"version":%d,"role":"employee"}`, current.ID, current.Version))
	checkSession(afterPassword, 401)
	employee := loginWithPassword(t, router, current.Name, replacement)
	checkSession(employee, 200)
	update("/users?fields=role", fmt.Sprintf(`{"ID":%d,"version":%d,"role":"customer"}`, current.ID, current.Version))
	checkSession(afterPassword, 401) // Restoring the former role never revives its token.
	checkSession(employee, 401)
	fresh := loginWithPassword(t, router, current.Name, replacement)
	checkSession(fresh, 200)
	update("/users?fields=role,password", fmt.Sprintf(`{"ID":%d,"version":%d,"role":"customer","password":""}`, current.ID, current.Version))
	checkSession(fresh, 200)
	update("/users?fields=password", fmt.Sprintf(`{"ID":%d,"version":%d,"password":%q}`, current.ID, current.Version, replacement))
	checkSession(fresh, 401) // Explicitly resetting the same password also replaces its bcrypt hash.
	checkSession(loginWithPassword(t, router, current.Name, replacement), 200)
	stored, err := repo.GetByID(context.Background(), current.ID)
	if err != nil || stored.AuthVersion != 5 {
		t.Fatalf("unexpected persisted session revision: %v", err)
	}
	// A pre-upgrade token without an authentication revision requires a new login.
	legacy := jwt.MapClaims{"iss": config.Issuer, "sub": fmt.Sprint(current.ID), "exp": time.Now().Add(time.Hour).Unix(), "UserID": current.ID, "UserRole": current.Role}
	legacyToken, err := jwt.NewWithClaims(jwt.SigningMethodHS256, legacy).SignedString([]byte(config.SecretKey))
	if err != nil {
		t.Fatal(err)
	}
	checkSession(legacyToken, 401)
	// An administrator changing their own password can complete that write, but
	// subsequent requests with its previously authenticated token are rejected.
	callAPI(t, router, "PUT", "/users?fields=password", admin, fmt.Sprintf(`{"ID":%d,"version":1,"password":%q}`, accounts[0].ID, replacement), 200)
	callAPI(t, router, "GET", "/users", admin, "", 401)
	admin = loginWithPassword(t, router, "admin", replacement)
	callAPI(t, router, "GET", "/users", admin, "", 200)
}

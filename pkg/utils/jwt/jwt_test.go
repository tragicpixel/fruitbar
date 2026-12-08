package jwt

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLoadConfigRequiresSecretAndBoundsDuration(t *testing.T) {
	t.Setenv("FRUITBAR_JWT_EXPIRATION_HOURS", "")
	t.Setenv("FRUITBAR_JWT_SECRET", "")
	if _, err := LoadConfig(); err == nil {
		t.Fatal("missing secret accepted")
	}
	t.Setenv("FRUITBAR_JWT_SECRET", strings.Repeat("a", 32))
	config, err := LoadConfig()
	if err != nil || config.ExpirationHours != 24 {
		t.Fatalf("bad defaults: %+v %v", config, err)
	}
	t.Setenv("FRUITBAR_JWT_EXPIRATION_HOURS", "2")
	config, err = LoadConfig()
	if err != nil || config.ExpirationHours != 2 {
		t.Fatalf("bad duration: %+v %v", config, err)
	}
	for _, value := range []string{"0", "-1", "8761", "not-a-number"} {
		t.Setenv("FRUITBAR_JWT_EXPIRATION_HOURS", value)
		if _, err := LoadConfig(); err == nil {
			t.Fatalf("accepted duration %q", value)
		}
	}
}

func TestGetTokenFromAuthHeader(t *testing.T) {
	for _, header := range []string{"", "Bearer", "Basic token", "xBearer token", "Bearer a b"} {
		if _, err := GetTokenFromAuthHeader(header); err == nil {
			t.Fatalf("accepted malformed header %q", header)
		}
	}
	if token, err := GetTokenFromAuthHeader("bearer token"); err != nil || token != "token" {
		t.Fatalf("valid bearer rejected: %q %v", token, err)
	}
	request := httptest.NewRequest("GET", "/", nil)
	if _, err := GetTokenClaims(request, nil); err == nil {
		t.Fatal("unauthenticated request accepted")
	}
}

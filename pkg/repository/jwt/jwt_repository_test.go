package jwt

import (
	"strings"
	"testing"
	"time"

	jwt "github.com/golang-jwt/jwt/v5"
	"github.com/tragicpixel/fruitbar/pkg/models"
	"gorm.io/gorm"
)

func TestTokenRoundTripAndValidation(t *testing.T) {
	repo := &JWTRepository{}
	config := models.JwtWrapper{SecretKey: strings.Repeat("a", 32), Issuer: "fruitbar", ExpirationHours: 2}
	user := models.User{Model: gorm.Model{ID: 7}, Name: "admin", Role: "admin", AuthVersion: 4}
	signed, err := repo.GenerateToken(&config, &user)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := repo.ValidateToken(&config, signed)
	if err != nil || claims.UserID != 7 || claims.UserRole != "admin" || claims.AuthVersion != 4 {
		t.Fatalf("roundtrip failed: %+v %v", claims, err)
	}
	if remaining := time.Until(claims.ExpiresAt.Time); remaining < 119*time.Minute || remaining > 121*time.Minute {
		t.Fatalf("incorrect expiration: %v", remaining)
	}
	tests := []struct {
		name   string
		mutate func(*models.JwtClaim)
		method jwt.SigningMethod
		key    string
	}{
		{"expired", func(c *models.JwtClaim) { c.ExpiresAt = jwt.NewNumericDate(time.Now().Add(-time.Minute)) }, jwt.SigningMethodHS256, config.SecretKey},
		{"missing expiry", func(c *models.JwtClaim) { c.ExpiresAt = nil }, jwt.SigningMethodHS256, config.SecretKey},
		{"wrong issuer", func(c *models.JwtClaim) { c.Issuer = "other" }, jwt.SigningMethodHS256, config.SecretKey},
		{"missing issuer", func(c *models.JwtClaim) { c.Issuer = "" }, jwt.SigningMethodHS256, config.SecretKey},
		{"wrong algorithm", func(c *models.JwtClaim) {}, jwt.SigningMethodHS512, config.SecretKey},
		{"wrong signature", func(c *models.JwtClaim) {}, jwt.SigningMethodHS256, strings.Repeat("b", 32)},
		{"bad role", func(c *models.JwtClaim) { c.UserRole = "owner" }, jwt.SigningMethodHS256, config.SecretKey},
		{"bad subject", func(c *models.JwtClaim) { c.Subject = "99" }, jwt.SigningMethodHS256, config.SecretKey},
		{"zero session revision", func(c *models.JwtClaim) { c.AuthVersion = 0 }, jwt.SigningMethodHS256, config.SecretKey},
		{"negative session revision", func(c *models.JwtClaim) { c.AuthVersion = -1 }, jwt.SigningMethodHS256, config.SecretKey},
		{"unsafe session revision", func(c *models.JwtClaim) { c.AuthVersion = models.MaxVersion + 1 }, jwt.SigningMethodHS256, config.SecretKey},
		{"future issued at", func(c *models.JwtClaim) { c.IssuedAt = jwt.NewNumericDate(time.Now().Add(time.Hour)) }, jwt.SigningMethodHS256, config.SecretKey},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			copy := *claims
			tc.mutate(&copy)
			token, err := jwt.NewWithClaims(tc.method, copy).SignedString([]byte(tc.key))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := repo.ValidateToken(&config, token); err == nil {
				t.Fatal("invalid token accepted")
			}
		})
	}
}

func TestSessionRevisionIsRequiredForIssuingAndReadingTokens(t *testing.T) {
	repo := &JWTRepository{}
	config := models.JwtWrapper{SecretKey: strings.Repeat("a", 32), Issuer: "fruitbar", ExpirationHours: 2}
	for _, version := range []int64{0, -1, models.MaxVersion + 1} {
		user := &models.User{Model: gorm.Model{ID: 7}, Role: "admin", AuthVersion: version}
		if _, err := repo.GenerateToken(&config, user); err == nil {
			t.Fatalf("issued token with invalid session revision %d", version)
		}
	}
	for _, value := range []any{nil, "1", 1.5} {
		claims := jwt.MapClaims{"sub": "7", "iss": config.Issuer, "exp": time.Now().Add(time.Hour).Unix(), "UserID": 7, "UserRole": "admin"}
		if value != nil {
			claims["AuthVersion"] = value
		}
		token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(config.SecretKey))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := repo.ValidateToken(&config, token); err == nil {
			t.Fatalf("accepted missing or malformed session revision %v", value)
		}
	}
}

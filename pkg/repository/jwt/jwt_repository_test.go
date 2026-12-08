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
	user := models.User{Model: gorm.Model{ID: 7}, Name: "admin", Role: "admin"}
	signed, err := repo.GenerateToken(&config, &user)
	if err != nil {
		t.Fatal(err)
	}
	claims, err := repo.ValidateToken(&config, signed)
	if err != nil || claims.UserID != 7 || claims.UserRole != "admin" {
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

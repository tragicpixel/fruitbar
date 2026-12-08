package jwt

import (
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"

	"github.com/tragicpixel/fruitbar/pkg/models"
	"github.com/tragicpixel/fruitbar/pkg/repository"
)

const (
	ISSUER               = "fruitbar"
	JWT_EXPIRATION_HOURS = 24
)

// LoadConfig rejects missing/weak secrets instead of falling back to a public key.
func LoadConfig() (models.JwtWrapper, error) {
	secret := os.Getenv("FRUITBAR_JWT_SECRET")
	if len(secret) < 32 || strings.TrimSpace(secret) == "" {
		return models.JwtWrapper{}, errors.New("FRUITBAR_JWT_SECRET must contain at least 32 bytes")
	}
	hours := int64(JWT_EXPIRATION_HOURS)
	if value := os.Getenv("FRUITBAR_JWT_EXPIRATION_HOURS"); value != "" {
		parsed, err := strconv.ParseInt(value, 10, 64)
		if err != nil || parsed < 1 || parsed > 8760 {
			return models.JwtWrapper{}, errors.New("FRUITBAR_JWT_EXPIRATION_HOURS must be an integer from 1 to 8760")
		}
		hours = parsed
	}
	return models.JwtWrapper{SecretKey: secret, Issuer: ISSUER, ExpirationHours: hours}, nil
}

func GetTokenFromAuthHeader(auth string) (string, error) {
	parts := strings.Fields(auth)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return "", errors.New("expected Authorization: Bearer <token>")
	}
	return parts[1], nil
}

func GetTokenClaims(r *http.Request, jwtRepo repository.Jwt) (*models.JwtClaim, error) {
	token, err := GetTokenFromAuthHeader(r.Header.Get("Authorization"))
	if err != nil {
		return nil, err
	}
	config, err := LoadConfig()
	if err != nil {
		return nil, err
	}
	claims, err := jwtRepo.ValidateToken(&config, token)
	if err != nil {
		return nil, fmt.Errorf("invalid authorization token: %w", err)
	}
	return claims, nil
}

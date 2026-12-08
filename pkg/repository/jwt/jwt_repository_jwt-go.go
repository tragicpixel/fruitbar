package jwt

import (
	"errors"
	"strconv"
	"time"

	jwt "github.com/golang-jwt/jwt/v5"
	"github.com/tragicpixel/fruitbar/pkg/models"
	"github.com/tragicpixel/fruitbar/pkg/models/roles"
	"github.com/tragicpixel/fruitbar/pkg/repository"
)

type JWTRepository struct{}

func NewJWTRepository() repository.Jwt { return &JWTRepository{} }

func validateConfig(j *models.JwtWrapper) error {
	if j == nil || len(j.SecretKey) < 32 || j.Issuer == "" || j.ExpirationHours < 1 || j.ExpirationHours > 8760 {
		return errors.New("invalid JWT configuration")
	}
	return nil
}

func (r *JWTRepository) GenerateToken(j *models.JwtWrapper, u *models.User) (string, error) {
	if err := validateConfig(j); err != nil {
		return "", err
	}
	if u == nil || u.ID == 0 || roles.IsValid(u.Role) != nil || models.ValidateVersion(u.AuthVersion) != nil {
		return "", errors.New("invalid token user")
	}
	now := time.Now()
	claims := models.JwtClaim{
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Hour * time.Duration(j.ExpirationHours))),
			IssuedAt:  jwt.NewNumericDate(now),
			Issuer:    j.Issuer,
			Subject:   strconv.FormatUint(uint64(u.ID), 10),
		},
		UserID: u.ID, UserName: u.Name, UserRole: u.Role, AuthVersion: u.AuthVersion,
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(j.SecretKey))
}

func (r *JWTRepository) ValidateToken(j *models.JwtWrapper, signedToken string) (*models.JwtClaim, error) {
	if err := validateConfig(j); err != nil {
		return nil, err
	}
	claims := &models.JwtClaim{}
	token, err := jwt.ParseWithClaims(signedToken, claims, func(token *jwt.Token) (interface{}, error) {
		return []byte(j.SecretKey), nil
	}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithIssuer(j.Issuer), jwt.WithExpirationRequired(), jwt.WithIssuedAt())
	if err != nil {
		return nil, err
	}
	if !token.Valid || claims.UserID == 0 || roles.IsValid(claims.UserRole) != nil || models.ValidateVersion(claims.AuthVersion) != nil || claims.Subject != strconv.FormatUint(uint64(claims.UserID), 10) {
		return nil, errors.New("invalid token claims")
	}
	return claims, nil
}

func (r *JWTRepository) GetRole(j *models.JwtWrapper, signedToken string) (string, error) {
	claims, err := r.ValidateToken(j, signedToken)
	if err != nil {
		return "", err
	}
	return claims.UserRole, nil
}

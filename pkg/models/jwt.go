package models

import jwt "github.com/golang-jwt/jwt/v5"

// JwtWrapper holds vital information about a given JSON web token for the fruitbar application.
type JwtWrapper struct {
	SecretKey       string
	Issuer          string
	ExpirationHours int64
}

// JwtClaim holds the standard JWT claim in addition to any other claims made that will need to be verified by the fruitbar application.
type JwtClaim struct {
	jwt.RegisteredClaims
	UserID      uint
	UserName    string
	UserRole    string
	AuthVersion int64
}

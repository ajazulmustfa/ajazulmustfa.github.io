package models

import "github.com/golang-jwt/jwt/v5"

type LoginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type TokenResponse struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type"`
	ExpiresIn   int64  `json:"expires_in"`
}

type Claims struct {
	Role string `json:"role"`
	jwt.RegisteredClaims
}

type AuthUser struct {
	Email string `json:"email"`
	Role  string `json:"role"`
}

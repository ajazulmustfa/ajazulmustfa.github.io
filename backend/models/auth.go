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
	RefreshToken string `json:"refresh_token,omitempty"`
	SessionExpiresIn int64 `json:"session_expires_in,omitempty"`
}

type Claims struct {
	Role string `json:"role"`
	SessionID string `json:"sid,omitempty"`
	AccountVersion int64 `json:"av,omitempty"`
	Workspace string `json:"-"`
	Owner bool `json:"-"`
	jwt.RegisteredClaims
}

type AuthUser struct {
	Email string `json:"email"`
	Role  string `json:"role"`
	Owner bool `json:"owner"`
}

package main

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
	"net/mail"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"portfolio/models"
	"portfolio/utils"
)

const (
	tokenIssuer   = "portfolio-api"
	tokenAudience = "portfolio-admin"
	tokenLifetime = 15 * time.Minute
)

var (
	ErrAuthUnavailable    = errors.New("admin authentication is not configured")
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrInvalidToken       = errors.New("invalid or expired access token")
)

type AuthService struct {
	email        string
	passwordHash []byte
	signingKey   []byte

	mu      sync.Mutex
	revoked map[string]time.Time
}

func AuthFromEnv() (*AuthService, error) {
	return NewAuthService(
		os.Getenv("ADMIN_EMAIL"),
		os.Getenv("ADMIN_PASSWORD_HASH"),
		os.Getenv("JWT_SECRET"),
	)
}

func NewAuthService(email, passwordHash, secret string) (*AuthService, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	address, err := mail.ParseAddress(email)
	if err != nil || address.Address != email {
		return nil, ErrAuthUnavailable
	}

	cost, err := bcrypt.Cost([]byte(passwordHash))
	if err != nil || cost < 10 || cost > 14 {
		return nil, ErrAuthUnavailable
	}

	key, err := base64.StdEncoding.DecodeString(secret)
	if err != nil || len(key) < 32 {
		return nil, ErrAuthUnavailable
	}

	return &AuthService{
		email:        email,
		passwordHash: []byte(passwordHash),
		signingKey:   key,
		revoked:      make(map[string]time.Time),
	}, nil
}

func (s *AuthService) Login(request models.LoginRequest) (models.TokenResponse, error) {
	if s == nil {
		return models.TokenResponse{}, ErrAuthUnavailable
	}

	email := strings.ToLower(strings.TrimSpace(request.Email))
	if request.Password == "" || len(request.Password) > 72 {
		return models.TokenResponse{}, ErrInvalidCredentials
	}

	// Verify the password even when the email is wrong.
	err := bcrypt.CompareHashAndPassword(s.passwordHash, []byte(request.Password))
	if err != nil || email != s.email {
		return models.TokenResponse{}, ErrInvalidCredentials
	}

	return s.createAccessToken()
}

func (s *AuthService) createAccessToken() (models.TokenResponse, error) {
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return models.TokenResponse{}, err
	}

	now := time.Now()
	claims := models.Claims{
		Role: "admin",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    tokenIssuer,
			Subject:   s.email,
			Audience:  jwt.ClaimStrings{tokenAudience},
			ExpiresAt: jwt.NewNumericDate(now.Add(tokenLifetime)),
			NotBefore: jwt.NewNumericDate(now),
			IssuedAt:  jwt.NewNumericDate(now),
			ID:        base64.RawURLEncoding.EncodeToString(id),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := token.SignedString(s.signingKey)
	if err != nil {
		return models.TokenResponse{}, err
	}

	return models.TokenResponse{
		AccessToken: signed,
		TokenType:   "Bearer",
		ExpiresIn:   int64(tokenLifetime.Seconds()),
	}, nil
}

func (s *AuthService) Verify(rawToken string) (*models.Claims, error) {
	if s == nil {
		return nil, ErrAuthUnavailable
	}
	if rawToken == "" || len(rawToken) > 4096 {
		return nil, ErrInvalidToken
	}

	claims := &models.Claims{}
	token, err := jwt.ParseWithClaims(rawToken, claims, s.tokenKey,
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(tokenIssuer),
		jwt.WithAudience(tokenAudience),
		jwt.WithExpirationRequired(),
		jwt.WithNotBeforeRequired(),
		jwt.WithIssuedAt(),
	)

	if err != nil || !token.Valid || claims.Subject != s.email || claims.ID == "" || claims.IssuedAt == nil || claims.Role == "" {
		return nil, ErrInvalidToken
	}

	s.mu.Lock()
	expiry, revoked := s.revoked[claims.ID]
	s.mu.Unlock()
	if revoked && time.Now().Before(expiry) {
		return nil, ErrInvalidToken
	}

	return claims, nil
}

// Logout revokes the current access token until it expires in this process.
func (s *AuthService) Logout(claims *models.Claims) {
	s.mu.Lock()
	defer s.mu.Unlock()

	now := time.Now()
	for id, expires := range s.revoked {
		if !now.Before(expires) {
			delete(s.revoked, id)
		}
	}
	s.revoked[claims.ID] = claims.ExpiresAt.Time
}

func (s *AuthService) tokenKey(_ *jwt.Token) (any, error) {
	return s.signingKey, nil
}

const claimsKey = "auth.claims"

func (s *AuthService) Authenticate(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	header := strings.Fields(c.GetHeader("Authorization"))
	if len(header) != 2 || !strings.EqualFold(header[0], "Bearer") {
		unauthorized(c)
		return
	}

	claims, err := s.Verify(header[1])
	if err != nil {
		unauthorized(c)
		return
	}

	c.Set(claimsKey, claims)
	c.Next()
}

func (s *AuthService) Authorize(c *gin.Context) {
	claims := getClaims(c)
	if claims == nil {
		unauthorized(c)
		return
	}
	if claims.Role != "admin" {
		utils.Error(c, http.StatusForbidden, "Insufficient permissions")
		return
	}
	c.Next()
}

func getClaims(c *gin.Context) *models.Claims {
	value, _ := c.Get(claimsKey)
	claims, _ := value.(*models.Claims)
	return claims
}

func unauthorized(c *gin.Context) {
	c.Header("WWW-Authenticate", "Bearer")
	utils.Error(c, http.StatusUnauthorized, "Valid access token required")
}

func (s *AuthService) LoginHandler(c *gin.Context) {
	c.Header("Cache-Control", "no-store")

	var request models.LoginRequest
	if err := utils.DecodeJSON(c, &request, 4096); err != nil {
		utils.Error(c, http.StatusBadRequest, "Invalid JSON request")
		return
	}

	response, err := s.Login(request)
	switch {
	case errors.Is(err, ErrAuthUnavailable):
		utils.Error(c, http.StatusServiceUnavailable, "Admin login is not configured")
	case errors.Is(err, ErrInvalidCredentials):
		utils.Error(c, http.StatusUnauthorized, "Invalid email or password")
	case err != nil:
		utils.Error(c, http.StatusInternalServerError, "Unable to create access token")
	default:
		c.JSON(http.StatusOK, response)
	}
}

func (s *AuthService) Me(c *gin.Context) {
	claims := getClaims(c)
	if claims == nil {
		unauthorized(c)
		return
	}
	c.JSON(http.StatusOK, models.AuthUser{
		Email: claims.Subject,
		Role:  claims.Role,
	})
}

func (s *AuthService) LogoutHandler(c *gin.Context) {
	claims := getClaims(c)
	if claims == nil {
		unauthorized(c)
		return
	}
	s.Logout(claims)
	c.Status(http.StatusNoContent)
}

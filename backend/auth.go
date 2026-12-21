package main

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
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
	tabLifetime = 24 * time.Hour
	maxTabSessions = 32
)

var (
	ErrAuthUnavailable    = errors.New("admin authentication is not configured")
	ErrInvalidCredentials = errors.New("invalid email or password")
	ErrInvalidToken       = errors.New("invalid or expired access token")
)

type AuthService struct {
	email        string
	passwordHash []byte
	passwordVersion int64
	passwordStore passwordStore
	resetSender resetEmailSender
	reset resetChallenge
	lastReset time.Time
	signingKey   []byte

	mu      sync.Mutex
	revoked map[string]time.Time
	tabSessions map[string]tabSession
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
		tabSessions: make(map[string]tabSession),
	}, nil
}

// validateCredentialsLocked requires the caller to hold s.mu.
func (s *AuthService) validateCredentialsLocked(request models.LoginRequest) error {
	if s == nil {
		return ErrAuthUnavailable
	}

	email := strings.ToLower(strings.TrimSpace(request.Email))
	if request.Password == "" || len(request.Password) > 72 {
		return ErrInvalidCredentials
	}

	// Verify the password even when the email is wrong.
	err := bcrypt.CompareHashAndPassword(s.passwordHash, []byte(request.Password))
	if err != nil || email != s.email {
		return ErrInvalidCredentials
	}

	return nil
}

func (s *AuthService) Login(request models.LoginRequest) (models.TokenResponse, error) {
	if s == nil {
		return models.TokenResponse{}, ErrAuthUnavailable
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.validateCredentialsLocked(request); err != nil {
		return models.TokenResponse{}, err
	}
	return s.createAccessToken("", time.Time{})
}

func (s *AuthService) createAccessToken(sessionID string, sessionExpiry time.Time) (models.TokenResponse, error) {
	id := make([]byte, 16)
	if _, err := rand.Read(id); err != nil {
		return models.TokenResponse{}, err
	}

	now := time.Now()
	expires := now.Add(tokenLifetime)
	if !sessionExpiry.IsZero() && sessionExpiry.Before(expires) {
		expires = sessionExpiry
	}
	if !expires.After(now) {
		return models.TokenResponse{}, ErrInvalidToken
	}
	claims := models.Claims{
		SessionID: sessionID,
		PasswordVersion: s.passwordVersion,
		Role: "admin",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    tokenIssuer,
			Subject:   s.email,
			Audience:  jwt.ClaimStrings{tokenAudience},
			ExpiresAt: jwt.NewNumericDate(expires),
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
		ExpiresIn:   int64(expires.Sub(now).Seconds()),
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
	session, tabExists := s.tabSessions[claims.SessionID]
	version := s.passwordVersion
	s.mu.Unlock()
	if claims.PasswordVersion != version {
		return nil, ErrInvalidToken
	}
	if claims.SessionID != "" && (!tabExists || !time.Now().Before(session.expires)) {
		return nil, ErrInvalidToken
	}
	if revoked && time.Now().Before(expiry) {
		return nil, ErrInvalidToken
	}

	return claims, nil
}

// Logout revokes the current access token until it expires in this process.
func (s *AuthService) Logout(claims *models.Claims) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if claims.SessionID != "" {
		delete(s.tabSessions, claims.SessionID)
		return
	}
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

type tabSession struct {
	hash [32]byte
	expires time.Time
}

// New tab sessions use an independently generated, server-tracked renewal secret.
// Only its hash is stored on the server. Access JWTs remain short-lived.
func (s *AuthService) TabLogin(request models.LoginRequest) (models.TokenResponse, error) {
	if s == nil {
		return models.TokenResponse{}, ErrAuthUnavailable
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.validateCredentialsLocked(request); err != nil {
		return models.TokenResponse{}, err
	}
	idBytes, secret := make([]byte, 16), make([]byte, 32)
	if _, err := rand.Read(idBytes); err != nil { return models.TokenResponse{}, err }
	if _, err := rand.Read(secret); err != nil { return models.TokenResponse{}, err }
	id := base64.RawURLEncoding.EncodeToString(idBytes)
	renewal := id + "." + base64.RawURLEncoding.EncodeToString(secret)
	now := time.Now()
	expiry := now.Add(tabLifetime)
	for key, session := range s.tabSessions {
		if !now.Before(session.expires) { delete(s.tabSessions, key) }
	}
	if len(s.tabSessions) >= maxTabSessions {
		return models.TokenResponse{}, ErrAuthUnavailable
	}
	response, err := s.createAccessToken(id, expiry)
	if err != nil { return models.TokenResponse{}, err }
	s.tabSessions[id] = tabSession{hash: sha256.Sum256([]byte(renewal)), expires: expiry}
	response.RefreshToken = renewal
	response.SessionExpiresIn = int64(tabLifetime.Seconds())
	return response, nil
}

func (s *AuthService) findTabSessionLocked(renewal string) (string, tabSession, bool) {
	if len(renewal) != 66 { return "", tabSession{}, false }
	id, _, ok := strings.Cut(renewal, ".")
	if !ok { return "", tabSession{}, false }
	session, exists := s.tabSessions[id]
	hash := sha256.Sum256([]byte(renewal))
	if !exists || subtle.ConstantTimeCompare(hash[:], session.hash[:]) != 1 || !time.Now().Before(session.expires) {
		return "", tabSession{}, false
	}
	return id, session, true
}

func (s *AuthService) RefreshTab(renewal string) (models.TokenResponse, error) {
	if s == nil { return models.TokenResponse{}, ErrAuthUnavailable }
	s.mu.Lock()
	defer s.mu.Unlock()
	id, session, ok := s.findTabSessionLocked(renewal)
	if !ok { return models.TokenResponse{}, ErrInvalidToken }
	return s.createAccessToken(id, session.expires)
}

func (s *AuthService) EndTab(renewal string) error {
	if s == nil { return ErrAuthUnavailable }
	s.mu.Lock()
	defer s.mu.Unlock()
	id, _, ok := s.findTabSessionLocked(renewal)
	if !ok { return ErrInvalidToken }
	delete(s.tabSessions, id)
	return nil
}

func (s *AuthService) TabLoginHandler(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request models.LoginRequest
	if err := utils.DecodeJSON(c, &request, 4096); err != nil {
		utils.Error(c, http.StatusBadRequest, "Invalid JSON request")
		return
	}
	response, err := s.TabLogin(request)
	writeTabResponse(c, response, err)
}

func tabBearer(c *gin.Context) string {
	fields := strings.Fields(c.GetHeader("Authorization"))
	if len(fields) != 2 || !strings.EqualFold(fields[0], "Bearer") { return "" }
	return fields[1]
}

func writeTabResponse(c *gin.Context, response models.TokenResponse, err error) {
	switch {
	case errors.Is(err, ErrAuthUnavailable):
		utils.Error(c, http.StatusServiceUnavailable, "Admin session unavailable")
	case errors.Is(err, ErrInvalidCredentials), errors.Is(err, ErrInvalidToken):
		unauthorized(c)
	case err != nil:
		utils.Error(c, http.StatusInternalServerError, "Unable to create access token")
	default:
		c.JSON(http.StatusOK, response)
	}
}

func (s *AuthService) RefreshTabHandler(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	response, err := s.RefreshTab(tabBearer(c))
	writeTabResponse(c, response, err)
}

func (s *AuthService) EndTabHandler(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if err := s.EndTab(tabBearer(c)); err != nil {
		unauthorized(c)
		return
	}
	c.Status(http.StatusNoContent)
}

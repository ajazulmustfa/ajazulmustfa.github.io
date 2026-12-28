package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"net/mail"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/jackc/pgx/v5/pgxpool"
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
	signingKey   []byte
	accounts *accountStore
	mail accountMailer
	workspaces *workspaceManager
	resetGate chan struct{}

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
		resetGate: make(chan struct{}, 2),
	}, nil
}

// Bind the persisted account store only after migrations succeed. With a
// configured database, do not fall back to the old environment password.
func authWithAccounts(pool *pgxpool.Pool) (*AuthService, error) {
	s, err := AuthFromEnv()
	if err != nil {
		return nil, err
	}
	if pool == nil {
		if os.Getenv("DATABASE_URL") != "" {
			return nil, ErrAuthUnavailable
		}
		return s, nil
	}
	s.accounts = &accountStore{pool: pool}
	s.mail = sendAccountEmail
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err = s.accounts.bootstrap(ctx, s.email, string(s.passwordHash)); err != nil {
		return nil, err
	}
	return s, nil
}

func (s *AuthService) accountIdentity(email string) (account, error) {
	if s.accounts == nil {
		if email != s.email {
			return account{}, ErrInvalidCredentials
		}
		return account{Email: s.email, Hash: string(s.passwordHash), Status: "active", Owner: true}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	a, err := s.accounts.byEmail(ctx, email)
	if err != nil || a.Status != "active" {
		return account{}, ErrInvalidCredentials
	}
	return a, nil
}

func (s *AuthService) validateCredentials(request models.LoginRequest) (account, error) {
	if s == nil {
		return account{}, ErrAuthUnavailable
	}
	email := strings.ToLower(strings.TrimSpace(request.Email))
	if request.Password == "" || len(request.Password) > 72 {
		return account{}, ErrInvalidCredentials
	}
	a, lookupErr := s.accountIdentity(email)
	hash := s.passwordHash
	if lookupErr == nil {
		hash = []byte(a.Hash)
	}
	// Verify a bcrypt hash even for an unknown or inactive account.
	err := bcrypt.CompareHashAndPassword(hash, []byte(request.Password))
	if err != nil || lookupErr != nil {
		return account{}, ErrInvalidCredentials
	}
	return a, nil
}

func (s *AuthService) Login(request models.LoginRequest) (models.TokenResponse, error) {
	a, err := s.validateCredentials(request)
	if err != nil {
		return models.TokenResponse{}, err
	}
	// The separately configured Basic client credentials belong to the owner.
	if !a.Owner {
		return models.TokenResponse{}, ErrInvalidCredentials
	}
	return s.createAccessToken(a, "", time.Time{})
}

func (s *AuthService) createAccessToken(a account, sessionID string, sessionExpiry time.Time) (models.TokenResponse, error) {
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
		AccountVersion: a.Version,
		Role: "admin",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    tokenIssuer,
			Subject:   a.Email,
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

	if err != nil || !token.Valid  || claims.ID == "" || claims.IssuedAt == nil || claims.Role == "" {
		return nil, ErrInvalidToken
	}

	a, err := s.accountIdentity(claims.Subject)
	if err != nil || a.Version != claims.AccountVersion {
		return nil, ErrInvalidToken
	}
	claims.Owner, claims.Workspace = a.Owner, a.Workspace
	s.mu.Lock()
	expiry, revoked := s.revoked[claims.ID]
	session, tabExists := s.tabSessions[claims.SessionID]
	s.mu.Unlock()
	if claims.SessionID != "" && (!tabExists || !time.Now().Before(session.expires) || session.email != a.Email || session.version != a.Version) {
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


const apiBasicChallenge = `Basic realm="ID7M API", charset="UTF-8"`

// apiBasicAuth gates the non-renewable client login. Browser tab login
// deliberately uses separate admin password authentication.
type apiBasicAuth struct {
	usernameHash [32]byte
	passwordHash [32]byte
}

func apiBasicAuthFromEnv() *apiBasicAuth {
	username := os.Getenv("API_BASIC_USERNAME")
	password := os.Getenv("API_BASIC_PASSWORD")
	if !validAPIUsername(username) || len(password) != 64 {
		return nil
	}
	// Use a dedicated, randomly generated 32-byte secret encoded as hex.
	if _, err := hex.DecodeString(password); err != nil {
		return nil
	}
	return &apiBasicAuth{
		usernameHash: sha256.Sum256([]byte(username)),
		passwordHash: sha256.Sum256([]byte(password)),
	}
}

func validAPIUsername(username string) bool {
	if len(username) == 0 || len(username) > 128 {
		return false
	}
	for _, ch := range username {
		if ch < 33 || ch > 126 || ch == ':' {
			return false
		}
	}
	return true
}

func (a *apiBasicAuth) require(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	if a == nil {
		utils.Error(c, http.StatusServiceUnavailable, "API client login is not configured")
		return
	}

	headers := c.Request.Header.Values("Authorization")
	if len(headers) != 1 || len(headers[0]) > 1024 {
		basicUnauthorized(c)
		return
	}
	username, password, ok := c.Request.BasicAuth()
	if !ok {
		basicUnauthorized(c)
		return
	}
	usernameHash := sha256.Sum256([]byte(username))
	passwordHash := sha256.Sum256([]byte(password))
	valid := subtle.ConstantTimeCompare(usernameHash[:], a.usernameHash[:]) &
		subtle.ConstantTimeCompare(passwordHash[:], a.passwordHash[:])
	if valid != 1 {
		basicUnauthorized(c)
		return
	}
	c.Next()
}

func basicUnauthorized(c *gin.Context) {
	c.Header("WWW-Authenticate", apiBasicChallenge)
	utils.Error(c, http.StatusUnauthorized, "Valid API client credentials required")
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
		Owner: claims.Owner,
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
	email string
	version int64
}

// New tab sessions use an independently generated, server-tracked renewal secret.
// Only its hash is stored on the server. Access JWTs remain short-lived.
func (s *AuthService) TabLogin(request models.LoginRequest) (models.TokenResponse, error) {
	a, err := s.validateCredentials(request)
	if err != nil {
		return models.TokenResponse{}, err
	}
	idBytes, secret := make([]byte, 16), make([]byte, 32)
	if _, err := rand.Read(idBytes); err != nil { return models.TokenResponse{}, err }
	if _, err := rand.Read(secret); err != nil { return models.TokenResponse{}, err }
	id := base64.RawURLEncoding.EncodeToString(idBytes)
	renewal := id + "." + base64.RawURLEncoding.EncodeToString(secret)
	now := time.Now()
	expiry := now.Add(tabLifetime)
	s.mu.Lock()
	defer s.mu.Unlock()
	activeForAccount := 0
	for key, session := range s.tabSessions {
		if !now.Before(session.expires) || (session.email == a.Email && session.version != a.Version) {
			delete(s.tabSessions, key)
			continue
		}
		if session.email == a.Email {
			activeForAccount++
		}
	}
	if len(s.tabSessions) >= maxTabSessions || (!a.Owner && activeForAccount >= 5) {
		return models.TokenResponse{}, ErrAuthUnavailable
	}
	response, err := s.createAccessToken(a, id, expiry)
	if err != nil { return models.TokenResponse{}, err }
	s.tabSessions[id] = tabSession{hash: sha256.Sum256([]byte(renewal)), expires: expiry, email: a.Email, version: a.Version}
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
	a, err := s.accountIdentity(session.email)
	if err != nil || a.Version != session.version {
		delete(s.tabSessions, id)
		return models.TokenResponse{}, ErrInvalidToken
	}
	return s.createAccessToken(a, id, session.expires)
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

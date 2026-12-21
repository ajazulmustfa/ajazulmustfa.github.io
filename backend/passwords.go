package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"

	"portfolio/models"
	"portfolio/services"
	"portfolio/utils"
)

const resetLifetime = 10 * time.Minute

var errPasswordPolicy = errors.New("invalid new password")

type passwordStore interface {
	Update(context.Context, string, int64, string) (int64, error)
}

type postgresPasswordStore struct{ pool *pgxpool.Pool }

func (p postgresPasswordStore) Update(ctx context.Context, email string, version int64, hash string) (int64, error) {
	var newVersion int64
	err := p.pool.QueryRow(ctx, `UPDATE admin_credentials
		SET password_hash=$1,version=version+1,updated_at=now()
		WHERE email=$2 AND version=$3 RETURNING version`, hash, email, version).Scan(&newVersion)
	return newVersion, err
}

func authForRouter(pool *pgxpool.Pool) *AuthService {
	auth, err := AuthFromEnv()
	if err != nil {
		return nil
	}
	// A configured database is authoritative. Never fall back to the bootstrap
	// password on database outages after password management has been enabled.
	if strings.TrimSpace(os.Getenv("DATABASE_URL")) == "" {
		return auth
	}
	if pool == nil {
		log.Print("Admin login unavailable: credential database is not ready.")
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	if err := auth.loadCredentials(ctx, pool); err != nil {
		log.Print("Admin login unavailable: credential initialization failed.")
		return nil
	}
	if services.AdminResetEmailAvailable() {
		auth.resetSender = services.SendAdminReset
	}
	return auth
}

func (s *AuthService) loadCredentials(ctx context.Context, pool *pgxpool.Pool) error {
	if _, err := pool.Exec(ctx, `INSERT INTO admin_credentials(email,password_hash)
		VALUES($1,$2) ON CONFLICT(email) DO NOTHING`, s.email, string(s.passwordHash)); err != nil {
		return err
	}
	var hash string
	var version int64
	if err := pool.QueryRow(ctx, "SELECT password_hash,version FROM admin_credentials WHERE email=$1", s.email).Scan(&hash, &version); err != nil {
		return err
	}
	cost, err := bcrypt.Cost([]byte(hash))
	if err != nil || cost < 10 || cost > 14 || version < 1 {
		return ErrAuthUnavailable
	}
	s.passwordHash = []byte(hash)
	s.passwordVersion = version
	s.passwordStore = postgresPasswordStore{pool: pool}
	return nil
}

type resetEmailSender func(context.Context, string, string) error

type resetChallenge struct {
	hash [32]byte
	expires time.Time
}

type changePasswordRequest struct {
	Email string `json:"email"`
	CurrentPassword string `json:"current_password"`
	NewPassword string `json:"new_password"`
}

type forgotPasswordRequest struct {
	Email string `json:"email"`
}

type resetPasswordRequest struct {
	Email string `json:"email"`
	Code string `json:"code"`
	NewPassword string `json:"new_password"`
}

func validNewPassword(value string) bool {
	return utf8.ValidString(value) && utf8.RuneCountInString(value) >= 12 && len(value) <= 72
}

func (s *AuthService) updatePasswordLocked(ctx context.Context, newPassword string) error {
	if !validNewPassword(newPassword) {
		return errPasswordPolicy
	}
	// Do not accept a no-op change/reset.
	if bcrypt.CompareHashAndPassword(s.passwordHash, []byte(newPassword)) == nil {
		return errPasswordPolicy
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), 12)
	if err != nil {
		return errPasswordPolicy
	}
	version, err := s.passwordStore.Update(ctx, s.email, s.passwordVersion, string(hash))
	if err != nil || version <= s.passwordVersion {
		return ErrAuthUnavailable
	}
	s.passwordHash = hash
	s.passwordVersion = version
	s.tabSessions = make(map[string]tabSession)
	s.revoked = make(map[string]time.Time)
	s.reset = resetChallenge{}
	return nil
}

func (s *AuthService) ChangePassword(ctx context.Context, request changePasswordRequest) error {
	if s == nil || s.passwordStore == nil {
		return ErrAuthUnavailable
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.validateCredentialsLocked(models.LoginRequest{Email: request.Email, Password: request.CurrentPassword}); err != nil {
		return err
	}
	return s.updatePasswordLocked(ctx, request.NewPassword)
}

func (s *AuthService) RequestPasswordReset(email string) error {
	if s == nil || s.passwordStore == nil || s.resetSender == nil {
		return ErrAuthUnavailable
	}
	// All eligible and ineligible addresses return the same response; mail is
	// addressed only to the configured administrator, never to submitted input.
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	if strings.ToLower(strings.TrimSpace(email)) != s.email || now.Sub(s.lastReset) < time.Minute {
		return nil
	}
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return ErrAuthUnavailable
	}
	code := base64.RawURLEncoding.EncodeToString(raw)
	challenge := resetChallenge{hash: sha256.Sum256([]byte(code)), expires: now.Add(resetLifetime)}
	s.reset = challenge
	s.lastReset = now
	go s.deliverReset(code, challenge)
	return nil
}

func (s *AuthService) deliverReset(code string, challenge resetChallenge) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := s.resetSender(ctx, s.email, code); err != nil {
		s.mu.Lock()
		if s.reset == challenge {
			s.reset = resetChallenge{}
		}
		s.mu.Unlock()
		log.Print("Admin reset email could not be delivered.")
	}
}

func (s *AuthService) ResetPassword(ctx context.Context, request resetPasswordRequest) error {
	if s == nil || s.passwordStore == nil || s.resetSender == nil {
		return ErrAuthUnavailable
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	code := strings.TrimSpace(request.Code)
	hash := sha256.Sum256([]byte(code))
	if strings.ToLower(strings.TrimSpace(request.Email)) != s.email || len(code) != 43 ||
		!time.Now().Before(s.reset.expires) || subtle.ConstantTimeCompare(hash[:], s.reset.hash[:]) != 1 {
		return ErrInvalidCredentials
	}
	return s.updatePasswordLocked(ctx, request.NewPassword)
}

func passwordResponse(c *gin.Context, err error) {
	switch {
	case err == nil:
		c.Status(http.StatusNoContent)
	case errors.Is(err, ErrInvalidCredentials):
		utils.Error(c, http.StatusUnauthorized, "Invalid credentials or reset code")
	case errors.Is(err, errPasswordPolicy):
		utils.Error(c, http.StatusBadRequest, "New password does not meet the policy or matches the current password")
	default:
		utils.Error(c, http.StatusServiceUnavailable, "Password management unavailable")
	}
}

func (s *AuthService) ChangePasswordHandler(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request changePasswordRequest
	if err := utils.DecodeJSON(c, &request, 4096); err != nil {
		utils.Error(c, http.StatusBadRequest, "Invalid request")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
	defer cancel()
	passwordResponse(c, s.ChangePassword(ctx, request))
}

func (s *AuthService) ForgotPasswordHandler(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request forgotPasswordRequest
	if err := utils.DecodeJSON(c, &request, 1024); err != nil {
		utils.Error(c, http.StatusBadRequest, "Invalid request")
		return
	}
	passwordResponse(c, s.RequestPasswordReset(request.Email))
}

func (s *AuthService) ResetPasswordHandler(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	var request resetPasswordRequest
	if err := utils.DecodeJSON(c, &request, 4096); err != nil {
		utils.Error(c, http.StatusBadRequest, "Invalid request")
		return
	}
	ctx, cancel := context.WithTimeout(c.Request.Context(), 8*time.Second)
	defer cancel()
	passwordResponse(c, s.ResetPassword(ctx, request))
}

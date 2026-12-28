package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"portfolio/middleware"
	"portfolio/utils"
)

func registerAccountRoutes(routes *gin.RouterGroup, auth *AuthService) {
	// Separate limits from password login. Basic client credentials remain
	// mandatory on /auth/login, not on these public browser account requests.
	routes.POST("/forgot-password", middleware.RateLimit(4), auth.ForgotPassword)
	routes.POST("/reset-password", middleware.RateLimit(5), auth.ResetPassword)
	routes.POST("/register", middleware.RateLimit(3), auth.RegisterAccount)
	routes.GET("/registrations", auth.Authenticate, auth.requireOwner, auth.Registrations)
	routes.POST("/registrations/decision", auth.Authenticate, auth.requireOwner, middleware.RateLimit(10), auth.RegistrationDecision)
}

func (s *AuthService) requireOwner(c *gin.Context) {
	claims := getClaims(c)
	if s == nil || claims == nil || !claims.Owner || claims.Role != "admin" || claims.Subject != s.email {
		utils.Error(c, http.StatusForbidden, "Owner access required")
		return
	}
	c.Next()
}

func (s *AuthService) requireAccountStore(c *gin.Context) bool {
	c.Header("Cache-Control", "no-store")
	if s == nil || s.accounts == nil {
		utils.Error(c, http.StatusServiceUnavailable, "Account management unavailable")
		return false
	}
	return true
}

func accountContext(c *gin.Context) (context.Context, context.CancelFunc) {
	return context.WithTimeout(c.Request.Context(), 20*time.Second)
}

func accountError(c *gin.Context, err error) {
	switch {
	case errors.Is(err, errAccountInput):
		utils.Error(c, http.StatusBadRequest, "Invalid account request or expired link")
	case errors.Is(err, errAccountConflict):
		utils.Error(c, http.StatusConflict, "Account status, limit or cooldown prevents this action")
	case errors.Is(err, errAccountMail):
		utils.Error(c, http.StatusBadGateway, "Account saved but activation email could not be sent. Retry after checking sender configuration.")
	default:
		utils.Error(c, http.StatusServiceUnavailable, "Account management unavailable")
	}
}

func (s *AuthService) RegisterAccount(c *gin.Context) {
	if !s.requireAccountStore(c) {
		return
	}
	var input struct {
		Name string `json:"name"`
		Email string `json:"email"`
	}
	if err := utils.DecodeJSON(c, &input, 2048); err != nil {
		accountError(c, errAccountInput)
		return
	}
	ctx, cancel := accountContext(c)
	defer cancel()
	created, err := s.accounts.register(ctx, input.Name, input.Email)
	if err != nil {
		accountError(c, err)
		return
	}
	if created {
		// The owner signs in for the decision; the link itself grants no access.
		if s.mail == nil || s.mail(ctx, s.email, "ID7M: administrator registration request", "A new account requested access. Sign in to review the request: "+accountLink+"#registrations") != nil {
			log.Print("ID7M registration saved; owner notification unavailable.")
		}
	}
	c.JSON(http.StatusAccepted, gin.H{"status": "accepted"})
}

func (s *AuthService) ForgotPassword(c *gin.Context) {
	if !s.requireAccountStore(c) {
		return
	}
	var input struct { Email string `json:"email"` }
	if err := utils.DecodeJSON(c, &input, 1024); err != nil {
		accountError(c, errAccountInput)
		return
	}
	email, valid := normalizeAccountEmail(input.Email)
	if !valid {
		accountError(c, errAccountInput)
		return
	}
	// Return the same generic response regardless of account existence.
	// Delivery happens on a bounded background queue; response does not wait
	// on provider latency or reveal whether an account exists.
	s.queueReset(email)
	c.JSON(http.StatusAccepted, gin.H{"status":"accepted"})
}

func (s *AuthService) ResetPassword(c *gin.Context) {
	if !s.requireAccountStore(c) {
		return
	}
	var input struct {
		Token string `json:"token"`
		Password string `json:"password"`
	}
	if err := utils.DecodeJSON(c, &input, 2048); err != nil {
		accountError(c, errAccountInput)
		return
	}
	ctx, cancel := accountContext(c)
	defer cancel()
	if err := s.accounts.consumeToken(ctx, input.Token, input.Password); err != nil {
		accountError(c, err)
		return
	}
	// Persistent auth_version makes both JWTs and tab renewals invalid.
	c.JSON(http.StatusOK, gin.H{"status":"success"})
}

func (s *AuthService) Registrations(c *gin.Context) {
	if !s.requireAccountStore(c) {
		return
	}
	ctx, cancel := accountContext(c)
	defer cancel()
	list, err := s.accounts.list(ctx)
	if err != nil {
		accountError(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"accounts":list,"mailConfigured":accountMailConfigured()})
}

func (s *AuthService) RegistrationDecision(c *gin.Context) {
	if !s.requireAccountStore(c) {
		return
	}
	var input struct {
		ID int64 `json:"id"`
		Action string `json:"action"`
	}
	if err := utils.DecodeJSON(c, &input, 1024); err != nil || input.ID <= 0 {
		accountError(c, errAccountInput)
		return
	}
	ctx, cancel := accountContext(c)
	defer cancel()
	a, err := s.accounts.decide(ctx,input.ID,input.Action)
	if err != nil {
		accountError(c, err)
		return
	}
	if a.Status=="blocked" && s.workspaces!=nil {
		s.workspaces.stop(a.Workspace)
	}
	if a.Status=="approved" {
		token, err := s.accounts.issueToken(ctx,a,"activate")
		if err != nil {
			accountError(c, err)
			return
		}
		if s.mail==nil || s.mail(ctx,a.Email,"ID7M: administrator access approved", "Your request was approved. Set your own password using this link within 24 hours: "+accountLink+"#activate="+token)!=nil {
			accountError(c, errAccountMail)
			return
		}
	}
	c.JSON(http.StatusOK, gin.H{"status":"success","account":a})
}

// A bounded sender gate prevents unlimited background goroutines or
// provider calls. Repeated requests coalesce at the database cooldown.
func (s *AuthService) queueReset(email string) {
	select {
	case s.resetGate <- struct{}{}:
		go s.deliverReset(email)
	default:
	}
}

func (s *AuthService) deliverReset(email string) {
	defer s.releaseReset()
	ctx, cancel := context.WithTimeout(context.Background(),20*time.Second)
	defer cancel()
	a, err := s.accounts.byEmail(ctx,email)
	if err != nil || a.Status != "active" {
		return
	}
	token, err := s.accounts.issueToken(ctx,a,"reset")
	if err != nil {
		return
	}
	if s.mail==nil || s.mail(ctx,a.Email,"ID7M: password reset","Reset your password using this link within 15 minutes. If you did not request a reset, ignore this email. "+accountLink+"#reset="+token)!=nil {
		log.Print("ID7M recovery notification unavailable.")
	}
}

func (s *AuthService) releaseReset() {
	<-s.resetGate
}

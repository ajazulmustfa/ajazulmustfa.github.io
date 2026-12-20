package main

import (
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"portfolio/models"
)

func TestAgentDashboard(t *testing.T) {
	key := configureAuth(t)
	router := NewRouter(fakeSender)
	const path = "/api/v1/admin/agent"

	for _, token := range []string{"", "invalid-token"} {
		result := authRequest(router, http.MethodGet, path, token, "")
		if result.Code != http.StatusUnauthorized {
			t.Fatalf("unauthenticated agent HTTP %d", result.Code)
		}
	}

	now := time.Now()
	claims := models.Claims{
		Role: "viewer",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    tokenIssuer,
			Subject:   testEmail,
			Audience:  jwt.ClaimStrings{tokenAudience},
			ID:        "agent-viewer",
			IssuedAt:  jwt.NewNumericDate(now.Add(-time.Minute)),
			NotBefore: jwt.NewNumericDate(now.Add(-time.Minute)),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Minute)),
		},
	}
	viewer := signedToken(t, key, claims, jwt.SigningMethodHS256)
	if result := authRequest(router, http.MethodGet, path, viewer, ""); result.Code != http.StatusForbidden {
		t.Fatalf("viewer agent HTTP %d", result.Code)
	}

	token := login(t, router)
	result := authRequest(router, http.MethodGet, path, token, "")
	if result.Code != http.StatusOK || result.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("agent HTTP %d: %s", result.Code, result.Body)
	}
	var dashboard struct {
		Phase      int    `json:"phase"`
		Automation string `json:"automation"`
		Modules    []struct {
			Name   string `json:"name"`
			Status string `json:"status"`
		} `json:"modules"`
	}
	if err := json.Unmarshal(result.Body.Bytes(), &dashboard); err != nil {
		t.Fatal(err)
	}
	if dashboard.Phase != 1 || dashboard.Automation != "disabled" || len(dashboard.Modules) != 4 {
		t.Fatalf("unexpected dashboard: %+v", dashboard)
	}
	for _, module := range dashboard.Modules {
		if module.Name == "" || module.Status != "planned" {
			t.Fatalf("unexpected module: %+v", module)
		}
	}

	if result := authRequest(router, http.MethodPost, "/api/v1/auth/logout", token, ""); result.Code != http.StatusNoContent {
		t.Fatalf("logout HTTP %d", result.Code)
	}
	if result := authRequest(router, http.MethodGet, path, token, ""); result.Code != http.StatusUnauthorized {
		t.Fatalf("revoked agent token HTTP %d", result.Code)
	}
}

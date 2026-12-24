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
	if dashboard.Phase != 2 || dashboard.Automation != "disabled" || len(dashboard.Modules) != 4 {
		t.Fatalf("unexpected dashboard: %+v", dashboard)
	}
	for _, module := range dashboard.Modules {
		expected := "planned"
		if module.Name == "Job finder" {
			expected = "available"
		}
		if module.Name == "" || module.Status != expected {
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

func TestJobRoutesRequireAdmin(t *testing.T) {
	key := configureAuth(t)
	t.Setenv("JOB_BOARDS", "")
	t.Setenv("DATABASE_URL", "")
	router := NewRouter(fakeSender)
	now := time.Now()
	viewer := signedToken(t, key, models.Claims{
		Role: "viewer",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer: tokenIssuer, Subject: testEmail, Audience: jwt.ClaimStrings{tokenAudience},
			ID: "job-viewer", IssuedAt: jwt.NewNumericDate(now.Add(-time.Minute)),
			NotBefore: jwt.NewNumericDate(now.Add(-time.Minute)), ExpiresAt: jwt.NewNumericDate(now.Add(time.Minute)),
		},
	}, jwt.SigningMethodHS256)
	for _, route := range []struct{ method, path string }{
		{"GET", "/jobs"}, {"GET", "/jobs/saved"}, {"POST", "/jobs/saved"}, {"POST", "/jobs/saved/remove"},
		{"GET", "/career/state"}, {"POST", "/career/sources"}, {"POST", "/career/discovery"}, {"POST", "/career/settings"}, {"POST", "/career/preparation"}, {"POST", "/career/email-apply"}, {"POST", "/career/email-apply/resume"}, {"POST", "/career/email-apply/resume/delete"},
		{"GET", "/career/resume"}, {"POST", "/career/resume/pdf"}, {"POST", "/career/messages"}, {"POST", "/career/messages/clear"}, {"POST", "/career/applications/update"}, {"POST", "/career/applications/prepare"}, {"GET", "/career/profile"}, {"POST", "/career/profile"}, {"GET", "/career/applications/1/draft"}, {"POST", "/career/applications/1/draft"},
	} {
		path := "/api/v1/admin" + route.path
		if result := authRequest(router, route.method, path, "", ""); result.Code != http.StatusUnauthorized {
			t.Fatalf("anonymous %s: %d", route.path, result.Code)
		}
		if result := authRequest(router, route.method, path, viewer, ""); result.Code != http.StatusForbidden {
			t.Fatalf("viewer %s: %d", route.path, result.Code)
		}
	}
	token := login(t, router)
	if result := authRequest(router, http.MethodGet, "/api/v1/admin/jobs", token, ""); result.Code != http.StatusServiceUnavailable {
		t.Fatalf("unconfigured jobs HTTP %d", result.Code)
	}
	if result := authRequest(router, http.MethodGet, "/api/v1/admin/jobs/saved", token, ""); result.Code != http.StatusServiceUnavailable {
		t.Fatalf("unconfigured saved jobs HTTP %d", result.Code)
	}
	if result := authRequest(router, http.MethodGet, "/api/v1/admin/jobs?workplace=invalid", token, ""); result.Code != http.StatusBadRequest {
		t.Fatalf("invalid filter HTTP %d", result.Code)
	}
}

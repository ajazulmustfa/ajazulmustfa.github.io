package main

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"golang.org/x/crypto/bcrypt"

	"portfolio/models"
)

const testEmail = "admin@example.com"
const testPassword = "test-only-admin-password"
const testAPIUsername = "test-client"
const testAPIPassword = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"

func configureAuth(t *testing.T) []byte {
	t.Helper()

	hash, err := bcrypt.GenerateFromPassword([]byte(testPassword), 10)
	if err != nil {
		t.Fatal(err)
	}
	key := make([]byte, 32)
	if _, err := rand.Read(key); err != nil {
		t.Fatal(err)
	}

	t.Setenv("ADMIN_EMAIL", testEmail)
	t.Setenv("ADMIN_PASSWORD_HASH", string(hash))
	t.Setenv("JWT_SECRET", base64.StdEncoding.EncodeToString(key))
	t.Setenv("API_BASIC_USERNAME", testAPIUsername)
	t.Setenv("API_BASIC_PASSWORD", testAPIPassword)
	return key
}

func authRequest(router http.Handler, method, path, token, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}


func basicLoginRequest(router http.Handler, username, password, body string) *httptest.ResponseRecorder {
	request := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(body))
	request.SetBasicAuth(username, password)
	request.Header.Set("Content-Type", "application/json")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	return response
}

func login(t *testing.T, router http.Handler) string {
	t.Helper()
	body, _ := json.Marshal(models.LoginRequest{Email: testEmail, Password: testPassword})
	response := basicLoginRequest(router, testAPIUsername, testAPIPassword, string(body))
	if response.Code != http.StatusOK {
		t.Fatalf("login HTTP %d: %s", response.Code, response.Body)
	}
	if response.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("login response permits caching")
	}
	var token models.TokenResponse
	if err := json.Unmarshal(response.Body.Bytes(), &token); err != nil {
		t.Fatal(err)
	}
	if token.AccessToken == "" || token.TokenType != "Bearer" || token.ExpiresIn != 900 {
		t.Fatalf("invalid token response: %+v", token)
	}
	return token.AccessToken
}

func TestAuthFlow(t *testing.T) {
	configureAuth(t)
	router := NewRouter(fakeSender)

	// The portfolio remains public.
	if result := authRequest(router, http.MethodGet, "/api/v1/profile", "", ""); result.Code != http.StatusOK {
		t.Fatalf("public profile HTTP %d", result.Code)
	}

	const adminPath = "/api/v1/admin/overview"
	if result := authRequest(router, http.MethodGet, adminPath, "", ""); result.Code != http.StatusUnauthorized {
		t.Fatalf("unauthenticated admin HTTP %d", result.Code)
	}

	wrong := `{"email":"admin@example.com","password":"wrong-password"}`
	if result := basicLoginRequest(router, testAPIUsername, testAPIPassword, wrong); result.Code != http.StatusUnauthorized {
		t.Fatalf("wrong credentials HTTP %d", result.Code)
	}

	// A caller cannot supply their own role in the login request.
	roleInjection := `{"email":"admin@example.com","password":"test-only-admin-password","role":"admin"}`
	if result := basicLoginRequest(router, testAPIUsername, testAPIPassword, roleInjection); result.Code != http.StatusBadRequest {
		t.Fatalf("unexpected role accepted: HTTP %d", result.Code)
	}

	token := login(t, router)
	me := authRequest(router, http.MethodGet, "/api/v1/auth/me", token, "")
	if me.Code != http.StatusOK {
		t.Fatalf("me HTTP %d: %s", me.Code, me.Body)
	}
	var user models.AuthUser
	if err := json.Unmarshal(me.Body.Bytes(), &user); err != nil || user.Email != testEmail || user.Role != "admin" {
		t.Fatalf("unexpected identity: %+v", user)
	}

	overview := authRequest(router, http.MethodGet, adminPath, token, "")
	if overview.Code != http.StatusOK || !bytes.Contains(overview.Body.Bytes(), []byte("project_count")) {
		t.Fatalf("admin overview HTTP %d: %s", overview.Code, overview.Body)
	}
	if bytes.Contains(overview.Body.Bytes(), []byte("JWT_SECRET")) || bytes.Contains(overview.Body.Bytes(), []byte("password")) {
		t.Fatal("private configuration leaked")
	}

	logout := authRequest(router, http.MethodPost, "/api/v1/auth/logout", token, "")
	if logout.Code != http.StatusNoContent {
		t.Fatalf("logout HTTP %d: %s", logout.Code, logout.Body)
	}
	if result := authRequest(router, http.MethodGet, adminPath, token, ""); result.Code != http.StatusUnauthorized {
		t.Fatalf("revoked token accepted: HTTP %d", result.Code)
	}

	// Revoking one token does not revoke a second, independently issued token.
	secondToken := login(t, router)
	if result := authRequest(router, http.MethodGet, adminPath, secondToken, ""); result.Code != http.StatusOK {
		t.Fatalf("new token HTTP %d", result.Code)
	}
}

func signedToken(t *testing.T, key []byte, claims models.Claims, method jwt.SigningMethod) string {
	t.Helper()
	token, err := jwt.NewWithClaims(method, claims).SignedString(key)
	if err != nil {
		t.Fatal(err)
	}
	return token
}

func TestAuthorizationAndTokenValidation(t *testing.T) {
	key := configureAuth(t)
	router := NewRouter(fakeSender)
	now := time.Now()

	validClaims := models.Claims{
		Role: "admin",
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "portfolio-api",
			Subject:   testEmail,
			Audience:  jwt.ClaimStrings{"portfolio-admin"},
			ID:        "test-id",
			IssuedAt:  jwt.NewNumericDate(now.Add(-time.Minute)),
			NotBefore: jwt.NewNumericDate(now.Add(-time.Minute)),
			ExpiresAt: jwt.NewNumericDate(now.Add(time.Minute)),
		},
	}

	viewerClaims := validClaims
	viewerClaims.Role = "viewer"
	viewerToken := signedToken(t, key, viewerClaims, jwt.SigningMethodHS256)
	if result := authRequest(router, http.MethodGet, "/api/v1/auth/me", viewerToken, ""); result.Code != http.StatusOK {
		t.Fatalf("viewer authentication HTTP %d", result.Code)
	}
	if result := authRequest(router, http.MethodGet, "/api/v1/admin/overview", viewerToken, ""); result.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for viewer, got %d", result.Code)
	}

	for _, name := range []string{
		"expired", "missing expiry", "future not-before", "missing not-before",
		"wrong issuer", "wrong audience", "wrong subject", "missing token ID",
	} {
		claims := validClaims
		switch name {
		case "expired":
			claims.ExpiresAt = jwt.NewNumericDate(now.Add(-time.Second))
		case "missing expiry":
			claims.ExpiresAt = nil
		case "future not-before":
			claims.NotBefore = jwt.NewNumericDate(now.Add(time.Hour))
		case "missing not-before":
			claims.NotBefore = nil
		case "wrong issuer":
			claims.Issuer = "other-service"
		case "wrong audience":
			claims.Audience = jwt.ClaimStrings{"other-service"}
		case "wrong subject":
			claims.Subject = "other@example.com"
		case "missing token ID":
			claims.ID = ""
		}
		token := signedToken(t, key, claims, jwt.SigningMethodHS256)
		if result := authRequest(router, http.MethodGet, "/api/v1/admin/overview", token, ""); result.Code != http.StatusUnauthorized {
			t.Errorf("%s: invalid token HTTP %d", name, result.Code)
		}
	}

	wrongKey := make([]byte, 32)
	if _, err := rand.Read(wrongKey); err != nil {
		t.Fatal(err)
	}
	tokens := []string{
		"not-a-jwt",
		signedToken(t, wrongKey, validClaims, jwt.SigningMethodHS256),
		signedToken(t, key, validClaims, jwt.SigningMethodHS384),
	}
	for _, token := range tokens {
		if result := authRequest(router, http.MethodGet, "/api/v1/admin/overview", token, ""); result.Code != http.StatusUnauthorized {
			t.Fatalf("invalid signature or algorithm HTTP %d", result.Code)
		}
	}
}

func TestDisabledAuthAndLoginRateLimit(t *testing.T) {
	t.Setenv("ADMIN_EMAIL", "")
	t.Setenv("ADMIN_PASSWORD_HASH", "")
	t.Setenv("JWT_SECRET", "")
	t.Setenv("API_BASIC_USERNAME", "")
	t.Setenv("API_BASIC_PASSWORD", "")
	router := NewRouter(fakeSender)

	if result := authRequest(router, http.MethodPost, "/api/v1/auth/login", "", "{}"); result.Code != http.StatusServiceUnavailable {
		t.Fatalf("unconfigured auth HTTP %d", result.Code)
	}
	if result := authRequest(router, http.MethodGet, "/api/v1/admin/overview", "fake", ""); result.Code != http.StatusUnauthorized {
		t.Fatalf("disabled auth exposed admin HTTP %d", result.Code)
	}

	configureAuth(t)
	router = NewRouter(fakeSender)
	for i := 0; i < 8; i++ {
		result := basicLoginRequest(router, testAPIUsername, testAPIPassword, `{"email":"admin@example.com","password":"bad"}`)
		if result.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d HTTP %d", i, result.Code)
		}
	}
	result := authRequest(router, http.MethodPost, "/api/v1/auth/tab/login", "", "{}")
	if result.Code != http.StatusTooManyRequests || result.Header().Get("Retry-After") == "" {
		t.Fatalf("login limit HTTP %d", result.Code)
	}
}

func TestAuthorizationCORS(t *testing.T) {
	t.Setenv("CONTACT_ALLOWED_ORIGIN", "https://ajazulmustfa.github.io")
	router := NewRouter(fakeSender)

	request := httptest.NewRequest(http.MethodOptions, "/api/v1/admin/overview", nil)
	request.Header.Set("Origin", "https://ajazulmustfa.github.io")
	request.Header.Set("Access-Control-Request-Method", "GET")
	request.Header.Set("Access-Control-Request-Headers", "Authorization")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)

	if response.Code != http.StatusNoContent || !strings.Contains(response.Header().Get("Access-Control-Allow-Headers"), "Authorization") {
		t.Fatalf("admin preflight HTTP %d: %v", response.Code, response.Header())
	}
}

func TestRenewableTabSession(t *testing.T) {
	configureAuth(t)
	router := NewRouter(fakeSender)
	body, _ := json.Marshal(models.LoginRequest{Email: testEmail, Password: testPassword})
	result := authRequest(router, http.MethodPost, "/api/v1/auth/tab/login", "", string(body))
	if result.Code != http.StatusOK {
		t.Fatalf("tab login HTTP %d", result.Code)
	}
	var session models.TokenResponse
	if err := json.Unmarshal(result.Body.Bytes(), &session); err != nil {
		t.Fatal(err)
	}
	if session.AccessToken == "" || session.ExpiresIn != 900 || session.SessionExpiresIn != 86400 || session.RefreshToken == "" {
		t.Fatal("unexpected tab session")
	}
	if result := authRequest(router, http.MethodGet, "/api/v1/admin/overview", session.RefreshToken, ""); result.Code != http.StatusUnauthorized {
		t.Fatal("renewal secret accepted as access JWT")
	}
	result = authRequest(router, http.MethodPost, "/api/v1/auth/tab/refresh", session.RefreshToken, "")
	if result.Code != http.StatusOK {
		t.Fatalf("refresh HTTP %d", result.Code)
	}
	var refreshed models.TokenResponse
	if err := json.Unmarshal(result.Body.Bytes(), &refreshed); err != nil {
		t.Fatal(err)
	}
	if refreshed.AccessToken == "" || refreshed.AccessToken == session.AccessToken || refreshed.RefreshToken != "" {
		t.Fatal("unexpected renewal response")
	}
	if result := authRequest(router, http.MethodGet, "/api/v1/admin/overview", refreshed.AccessToken, ""); result.Code != http.StatusOK {
		t.Fatal("refreshed JWT rejected")
	}
	if result := authRequest(router, http.MethodPost, "/api/v1/auth/tab/logout", session.RefreshToken, ""); result.Code != http.StatusNoContent {
		t.Fatal("tab logout failed")
	}
	for _, token := range []string{session.AccessToken, refreshed.AccessToken} {
		if result := authRequest(router, http.MethodGet, "/api/v1/admin/overview", token, ""); result.Code != http.StatusUnauthorized {
			t.Fatal("tab-family JWT not revoked")
		}
	}
	if result := authRequest(router, http.MethodPost, "/api/v1/auth/tab/refresh", session.RefreshToken, ""); result.Code != http.StatusUnauthorized {
		t.Fatal("revoked renewal succeeded")
	}
}

func TestTabAbsoluteExpiry(t *testing.T) {
	configureAuth(t)
	auth, err := AuthFromEnv()
	if err != nil { t.Fatal(err) }
	session, err := auth.TabLogin(models.LoginRequest{Email: testEmail, Password: testPassword})
	if err != nil { t.Fatal(err) }
	id, _, _ := strings.Cut(session.RefreshToken, ".")
	record := auth.tabSessions[id]
	record.expires = time.Now().Add(-time.Second)
	auth.tabSessions[id] = record
	if _, err := auth.RefreshTab(session.RefreshToken); err == nil {
		t.Fatal("expired tab session renewed")
	}
	if _, err := auth.Verify(session.AccessToken); err == nil {
		t.Fatal("expired tab-family JWT accepted")
	}
}

func TestAPIClientBasicAuth(t *testing.T) {
	configureAuth(t)
	router := NewRouter(fakeSender)
	body, _ := json.Marshal(models.LoginRequest{Email: testEmail, Password: testPassword})

	for _, authorization := range []string{"", "Bearer fake", "Basic invalid-base64"} {
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if authorization != "" {
			req.Header.Set("Authorization", authorization)
		}
		result := httptest.NewRecorder()
		router.ServeHTTP(result, req)
		if result.Code != http.StatusUnauthorized ||
			result.Header().Get("WWW-Authenticate") != apiBasicChallenge ||
			result.Header().Get("Cache-Control") != "no-store" ||
			bytes.Contains(result.Body.Bytes(), []byte("access_token")) {
			t.Fatal("missing, malformed or wrong-scheme client authorization was accepted or improperly challenged")
		}
	}

	for _, credentials := range [][2]string{
		{"wrong-client", testAPIPassword},
		{testAPIUsername, strings.Repeat("f", 64)},
	} {
		result := basicLoginRequest(router, credentials[0], credentials[1], string(body))
		if result.Code != http.StatusUnauthorized || result.Header().Get("WWW-Authenticate") != apiBasicChallenge {
			t.Fatalf("incorrect client credentials HTTP %d", result.Code)
		}
		if strings.Contains(result.Body.String(), testAPIPassword) {
			t.Fatal("API password leaked")
		}
	}

	// Duplicate Authorization headers must not select a preferred credential.
	duplicate := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", bytes.NewReader(body))
	duplicate.Header.Set("Content-Type", "application/json")
	duplicate.SetBasicAuth(testAPIUsername, testAPIPassword)
	duplicate.Header.Add("Authorization", "Bearer other")
	result := httptest.NewRecorder()
	router.ServeHTTP(result, duplicate)
	if result.Code != http.StatusUnauthorized {
		t.Fatalf("duplicate client authorization HTTP %d", result.Code)
	}

	// Valid Basic Auth is not enough for a JWT.
	wrongAdmin := `{"email":"admin@example.com","password":"bad"}`
	result = basicLoginRequest(router, testAPIUsername, testAPIPassword, wrongAdmin)
	if result.Code != http.StatusUnauthorized || bytes.Contains(result.Body.Bytes(), []byte("access_token")) {
		t.Fatal("API client bypassed admin password authentication")
	}

	// Basic Auth plus valid admin login issues the normal Bearer token.
	token := login(t, router)
	if result := authRequest(router, http.MethodGet, "/api/v1/admin/overview", token, ""); result.Code != http.StatusOK {
		t.Fatalf("client-issued Bearer token HTTP %d", result.Code)
	}
	// Basic Auth cannot be used instead of a JWT at a private endpoint.
	protected := httptest.NewRequest(http.MethodGet, "/api/v1/admin/overview", nil)
	protected.SetBasicAuth(testAPIUsername, testAPIPassword)
	result = httptest.NewRecorder()
	router.ServeHTTP(result, protected)
	if result.Code != http.StatusUnauthorized || result.Header().Get("WWW-Authenticate") != "Bearer" {
		t.Fatal("client credentials alone accessed a protected route")
	}

	// Client gate failures and browser login attempts share the existing limit.
	if result := authRequest(router, http.MethodPost, "/api/v1/auth/tab/login", "", string(body)); result.Code != http.StatusTooManyRequests {
		t.Fatalf("shared login rate limit HTTP %d", result.Code)
	}
}

func TestUnconfiguredBasicAuthDoesNotDisableBrowserLogin(t *testing.T) {
	configureAuth(t)
	body, _ := json.Marshal(models.LoginRequest{Email: testEmail, Password: testPassword})
	for _, config := range [][2]string{
		{"", ""},
		{testAPIUsername, ""},
		{"", testAPIPassword},
		{"invalid:username", testAPIPassword},
		{testAPIUsername, "short"},
		{testAPIUsername, strings.Repeat("g", 64)},
	} {
		t.Setenv("API_BASIC_USERNAME", config[0])
		t.Setenv("API_BASIC_PASSWORD", config[1])
		router := NewRouter(fakeSender)

		if result := basicLoginRequest(router, testAPIUsername, testAPIPassword, string(body)); result.Code != http.StatusServiceUnavailable ||
			result.Header().Get("Cache-Control") != "no-store" ||
			bytes.Contains(result.Body.Bytes(), []byte("access_token")) {
			t.Fatalf("incomplete or invalid client configuration HTTP %d", result.Code)
		}
		if result := authRequest(router, http.MethodGet, "/api/v1/health", "", ""); result.Code != http.StatusOK {
			t.Fatalf("public health HTTP %d", result.Code)
		}
		if result := authRequest(router, http.MethodGet, "/api/v1/profile", "", ""); result.Code != http.StatusOK {
			t.Fatalf("public profile HTTP %d", result.Code)
		}
		result := authRequest(router, http.MethodPost, "/api/v1/auth/tab/login", "", string(body))
		var session models.TokenResponse
		if result.Code != http.StatusOK || json.Unmarshal(result.Body.Bytes(), &session) != nil ||
			session.AccessToken == "" || session.RefreshToken == "" {
			t.Fatalf("browser login with client login disabled HTTP %d", result.Code)
		}
		result = authRequest(router, http.MethodGet, "/api/v1/admin/overview", session.AccessToken, "")
		if result.Code != http.StatusOK {
			t.Fatalf("browser-issued token HTTP %d", result.Code)
		}
	}
}

func TestShortRoutesPreserveAuthAndSharedLoginLimit(t *testing.T) {
	configureAuth(t)
	t.Setenv("CONTACT_ALLOWED_ORIGIN", "https://ajazul.is-a.dev")
	router := NewRouter(fakeSender)
	body, _ := json.Marshal(models.LoginRequest{Email: testEmail, Password: testPassword})

	for _, prefix := range []string{"", legacyAPIPrefix} {
		result := authRequest(router, http.MethodPost, prefix+"/auth/login", "", string(body))
		if result.Code != http.StatusUnauthorized || result.Header().Get("WWW-Authenticate") != apiBasicChallenge {
			t.Fatalf("Basic Auth was not enforced for prefix %q", prefix)
		}
		result = authRequest(router, http.MethodGet, prefix+"/admin/career/state", "", "")
		if result.Code != http.StatusUnauthorized {
			t.Fatalf("Bearer Auth was not enforced for prefix %q", prefix)
		}
	}

	request := httptest.NewRequest(http.MethodPost, "/auth/login", bytes.NewReader(body))
	request.SetBasicAuth(testAPIUsername, testAPIPassword)
	request.Header.Set("Content-Type", "application/json")
	result := httptest.NewRecorder()
	router.ServeHTTP(result, request)
	var token models.TokenResponse
	if result.Code != http.StatusOK || json.Unmarshal(result.Body.Bytes(), &token) != nil || token.AccessToken == "" {
		t.Fatal("short login failed")
	}
	for _, prefix := range []string{"", legacyAPIPrefix} {
		result = authRequest(router, http.MethodGet, prefix+"/auth/me", token.AccessToken, "")
		if result.Code != http.StatusOK {
			t.Fatalf("shared token rejected for prefix %q", prefix)
		}
		request = httptest.NewRequest(http.MethodOptions, prefix+"/admin/career/state", nil)
		request.Header.Set("Origin", "https://ajazul.is-a.dev")
		result = httptest.NewRecorder()
		router.ServeHTTP(result, request)
		if result.Code != http.StatusNoContent || result.Header().Get("Access-Control-Allow-Origin") != "https://ajazul.is-a.dev" {
			t.Fatalf("CORS failed for prefix %q", prefix)
		}
	}

	// The first three login requests used the same limiter.
	for i := 0; i < 5; i++ {
		prefix := ""
		if i%2 == 0 {
			prefix = legacyAPIPrefix
		}
		result = authRequest(router, http.MethodPost, prefix+"/auth/login", "", string(body))
		if result.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d: HTTP %d", i, result.Code)
		}
	}
	result = authRequest(router, http.MethodPost, "/auth/tab/login", "", string(body))
	if result.Code != http.StatusTooManyRequests {
		t.Fatalf("short and old login paths did not share rate limit: %d", result.Code)
	}
}

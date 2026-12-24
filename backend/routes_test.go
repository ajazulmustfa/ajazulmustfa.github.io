package main

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"portfolio/models"
	"strings"
	"testing"
)

func fakeSender(context.Context, models.ContactRequest) error {
	return nil
}

func TestReadRoutes(t *testing.T) {
	router := NewRouter(fakeSender)
	paths := []string{"health", "profile", "social-links", "skills", "projects", "experience", "expertise", "contact-types", "projects/stats"}
	for _, path := range paths {
		response := httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/"+path, nil))
		if response.Code != http.StatusOK {
			t.Errorf("%s: HTTP %d: %s", path, response.Code, response.Body)
		}
		if !json.Valid(response.Body.Bytes()) {
			t.Errorf("%s: invalid JSON: %s", path, response.Body)
		}
	}
}

func TestProjectFiltering(t *testing.T) {
	router := NewRouter(fakeSender)
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, "/api/v1/projects?type=backend", nil))
	var result models.ProjectList
	if response.Code != http.StatusOK || json.Unmarshal(response.Body.Bytes(), &result) != nil {
		t.Fatalf("bad response: %s", response.Body)
	}
	if len(result.Items) != 1 || result.Items[0].ID != "stats" {
		t.Fatalf("expected stats project, got %+v", result.Items)
	}

	tests := []struct {
		path string
		status int
	}{
		{"/api/v1/projects?type=unknown", http.StatusBadRequest},
		{"/api/v1/projects/missing", http.StatusNotFound},
	}
	for _, test := range tests {
		response = httptest.NewRecorder()
		router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, test.path, nil))
		if response.Code != test.status {
			t.Errorf("%s: got %d want %d", test.path, response.Code, test.status)
		}
	}
}

func TestContact(t *testing.T) {
	const valid = `{"name":" Jane Doe ","email":"jane@example.com","type":"Full-time opportunity","message":"Hello"}`
	sender := &contactTestSender{t: t}
	router := NewRouter(sender.send)

	for _, invalid := range []string{
		`{"name":"Jane","email":"invalid","type":"Other","message":"Hello"}`,
		`{"name":"Jane","email":"jane@example.com","type":"unknown","message":"Hello"}`,
		`{"name":"Jane","email":"jane@example.com","type":"Other","message":"Hello","extra":true}`,
	} {
		if response := authRequest(router, http.MethodPost, "/api/v1/contact", "", invalid); response.Code != http.StatusBadRequest {
			t.Errorf("invalid request got HTTP %d", response.Code)
		}
	}
	if response := authRequest(router, http.MethodPost, "/api/v1/contact", "", valid); response.Code != http.StatusOK || !strings.Contains(response.Body.String(), "sent") {
		t.Fatalf("valid inquiry failed: %s", response.Body)
	}
	if sender.calls != 1 {
		t.Errorf("expected one email call, got %d", sender.calls)
	}
	if response := authRequest(router, http.MethodPost, "/api/v1/contact", "", valid); response.Code != http.StatusOK {
		t.Fatalf("second inquiry failed: %s", response.Body)
	}
	if response := authRequest(router, http.MethodPost, "/api/v1/contact", "", valid); response.Code != http.StatusTooManyRequests {
		t.Errorf("rate limit got HTTP %d", response.Code)
	}
}

func TestEmailFailure(t *testing.T) {
	router := NewRouter(failingSender)
	response := httptest.NewRecorder()
	request := httptest.NewRequest(http.MethodPost, "/api/v1/contact",
		strings.NewReader(`{"name":"Jane","email":"jane@example.com","type":"Other","message":"Hello"}`))
	router.ServeHTTP(response, request)
	if response.Code != http.StatusServiceUnavailable {
		t.Errorf("expected 503, got %d", response.Code)
	}
	if strings.Contains(response.Body.String(), "provider unavailable") {
		t.Error("internal provider error leaked")
	}
}

func TestCORS(t *testing.T) {
	t.Setenv("CONTACT_ALLOWED_ORIGIN", "https://ajazulmustfa.github.io,https://ajazul.is-a.dev")
	router := NewRouter(fakeSender)

	for _, test := range []struct {
		origin string
		status int
	}{
		{"https://ajazulmustfa.github.io", http.StatusNoContent},
		{"https://ajazul.is-a.dev", http.StatusNoContent},
		{"https://unrelated.example", http.StatusForbidden},
		{"http://localhost:8080", http.StatusNoContent},
	} {
		request := httptest.NewRequest(http.MethodOptions, "http://localhost:8080/api/v1/contact", nil)
		request.Header.Set("Origin", test.origin)
		response := httptest.NewRecorder()
		router.ServeHTTP(response, request)
		if response.Code != test.status {
			t.Errorf("%s: got %d want %d", test.origin, response.Code, test.status)
		}
		if test.status == http.StatusNoContent && response.Header().Get("Access-Control-Allow-Origin") != test.origin {
			t.Errorf("missing CORS response for %s", test.origin)
		}
	}
}

func TestExportPages(t *testing.T) {
	dir := t.TempDir()
	if err := ExportPages(dir); err != nil {
		t.Fatal(err)
	}
	for _, filename := range []string{"profile.json", "projects/category/backend.json", "projects/category/all.json", "projects/stats.json", "contact-types.json"} {
		data, err := os.ReadFile(filepath.Join(dir, filename))
		if err != nil || !json.Valid(data) {
			t.Errorf("invalid snapshot %s: %v", filename, err)
		}
	}
}

type contactTestSender struct {
	t     *testing.T
	calls int
}

func (s *contactTestSender) send(_ context.Context, req models.ContactRequest) error {
	s.calls++
	if req.Name != "Jane Doe" || req.Type != "Full-time opportunity" {
		s.t.Errorf("unexpected request: %+v", req)
	}
	return nil
}

func failingSender(context.Context, models.ContactRequest) error {
	return errors.New("provider unavailable")
}

func TestShortAndLegacyReadRoutes(t *testing.T) {
	router := NewRouter(fakeSender)
	for _, path := range []string{
		"/health", "/profile", "/social-links", "/skills", "/projects?type=backend",
		"/projects/stats", "/experience", "/expertise", "/contact-types",
	} {
		short := authRequest(router, http.MethodGet, path, "", "")
		legacy := authRequest(router, http.MethodGet, legacyAPIPrefix+path, "", "")
		if short.Code != http.StatusOK || legacy.Code != short.Code ||
			short.Body.String() != legacy.Body.String() {
			t.Errorf("%s: short=%d legacy=%d", path, short.Code, legacy.Code)
		}
	}
	for _, path := range []string{"/admin/career/missing", "/api/v2/health", "/projects/missing"} {
		result := authRequest(router, http.MethodGet, path, "", "")
		if result.Code != http.StatusNotFound || !json.Valid(result.Body.Bytes()) {
			t.Errorf("%s: expected JSON 404, got %d", path, result.Code)
		}
	}
	if result := authRequest(router, http.MethodPost, "/health", "", "{}"); result.Code != http.StatusMethodNotAllowed {
		t.Errorf("wrong method: got %d", result.Code)
	}
}

func TestShortAPIPreservesStaticFrontend(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"index.html", "agent/index.html", "js/config.js"} {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(name), 0644); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("FRONTEND_DIR", dir)
	router := NewRouter(fakeSender)
	for path, expected := range map[string]string{
		"/": "index.html", "/agent/": "agent/index.html", "/js/config.js": "js/config.js",
	} {
		result := authRequest(router, http.MethodGet, path, "", "")
		if result.Code != http.StatusOK || result.Body.String() != expected {
			t.Errorf("static %s: %d %s", path, result.Code, result.Body)
		}
	}
}

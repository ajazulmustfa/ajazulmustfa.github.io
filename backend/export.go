package main

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"portfolio/repository"
	"portfolio/services"
)

// GitHub Pages cannot run Go. Export the actual read API responses at build
// time so the portfolio remains accessible before an HTTPS API is deployed.
func ExportPages(dir string) error {
	router := NewRouter(services.SendContact)
	endpoints := map[string]string{
		"profile.json": "/api/v1/profile",
		"experience.json": "/api/v1/experience",
		"skills.json": "/api/v1/skills",
		"social-links.json": "/api/v1/social-links",
		"expertise.json": "/api/v1/expertise",
		"contact-types.json": "/api/v1/contact-types",
		"projects.json": "/api/v1/projects",
	}
	for _, category := range repository.ProjectCategories() {
		endpoints["projects/category/"+category.ID+".json"] = "/api/v1/projects?type="+category.ID
	}
	for _, project := range repository.Projects() {
		endpoints["projects/"+project.ID+".json"] = "/api/v1/projects/"+project.ID
	}

	for filename, endpoint := range endpoints {
		if err := exportEndpoint(router, dir, filename, endpoint); err != nil {
			return err
		}
	}
	return nil
}

func exportEndpoint(router http.Handler, dir, filename, endpoint string) error {
	response := httptest.NewRecorder()
	router.ServeHTTP(response, httptest.NewRequest(http.MethodGet, endpoint, nil))
	if response.Code != http.StatusOK {
		return fmt.Errorf("export %s: HTTP %d", endpoint, response.Code)
	}

	path := filepath.Join(dir, filename)
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		return err
	}
	return os.WriteFile(path, response.Body.Bytes(), 0644)
}

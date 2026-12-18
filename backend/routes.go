package main

import (
	"net/http"
	"os"
	"portfolio/handlers"
	"portfolio/middleware"
	"strings"
)

func NewRouter(send handlers.SendContactFunc) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /api/v1/health", handlers.Health)
	mux.HandleFunc("GET /api/v1/profile", handlers.GetProfile)
	mux.HandleFunc("GET /api/v1/social-links", handlers.GetSocialLinks)
	mux.HandleFunc("GET /api/v1/skills", handlers.GetSkills)
	mux.HandleFunc("GET /api/v1/projects", handlers.GetProjects)
	mux.HandleFunc("GET /api/v1/projects/{id}", handlers.GetProject)
	mux.HandleFunc("GET /api/v1/experience", handlers.GetExperience)
	mux.HandleFunc("GET /api/v1/expertise", handlers.GetExpertise)
	mux.HandleFunc("GET /api/v1/contact-types", handlers.GetContactTypes)
	mux.HandleFunc("POST /api/v1/contact", middleware.ContactLimit(handlers.Contact(send)))

	// Serve the frontend from Go for local development. A separate HTTPS API
	// deployment can set FRONTEND_DIR to its own static assets directory.
	frontendDir := os.Getenv("FRONTEND_DIR")
	if frontendDir == "" {
		frontendDir = "../frontend"
	}
	files := http.FileServer(http.Dir(frontendDir))

	// Apply CORS only to API requests, not static images or scripts.
	api := middleware.CORS(mux, os.Getenv("CONTACT_ALLOWED_ORIGIN"))
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/") {
			api.ServeHTTP(w, r)
			return
		}
		files.ServeHTTP(w, r)
	})
}

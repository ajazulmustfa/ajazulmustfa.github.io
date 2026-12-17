package main

import (
 "portfolio/models"
 "portfolio/handlers"
)

func RegisterRoutes(app *models.Application) {
 app.Router.HandleFunc("POST /api/v1/contact", handlers.Contact)
 app.Router.HandleFunc("OPTIONS /api/v1/contact", handlers.Contact)
 app.Router.HandleFunc("GET /api/v1/health", handlers.Health)
 app.Router.HandleFunc("GET /api/v1/profile", handlers.GetProfile)
 app.Router.HandleFunc("GET /api/v1/social-links", handlers.GetSocialLinks)
 app.Router.HandleFunc("GET /api/v1/skills", handlers.GetSkills)
 app.Router.HandleFunc("GET /api/v1/projects", handlers.GetProjects)
 app.Router.HandleFunc("GET /api/v1/experience", handlers.GetExperience)
}

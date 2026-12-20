package main

import (
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"

	"portfolio/handlers"
	"portfolio/middleware"
	"portfolio/utils"
)

func NewRouter(send handlers.SendContactFunc) http.Handler {
	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(middleware.CORS(os.Getenv("CONTACT_ALLOWED_ORIGIN")))
	router.HandleMethodNotAllowed = true
	router.RedirectTrailingSlash = false
	router.SetTrustedProxies(nil)

	auth, _ := AuthFromEnv()

	api := router.Group("/api/v1")
	{
		api.GET("/health", handlers.Health)
		api.GET("/profile", handlers.GetProfile)
		api.GET("/social-links", handlers.GetSocialLinks)
		api.GET("/skills", handlers.GetSkills)
		api.GET("/projects", handlers.GetProjects)
		api.GET("/projects/:id", handlers.GetProject)
		api.GET("/experience", handlers.GetExperience)
		api.GET("/expertise", handlers.GetExpertise)
		api.GET("/contact-types", handlers.GetContactTypes)
		api.POST("/contact", middleware.RateLimit(5), handlers.Contact(send))
	}

	authRoutes := api.Group("/auth")
	{
		authRoutes.POST("/login", middleware.RateLimit(8), auth.LoginHandler)
		authRoutes.GET("/me", auth.Authenticate, auth.Me)
		authRoutes.POST("/logout", auth.Authenticate, auth.LogoutHandler)
	}

	admin := api.Group("/admin")
	admin.Use(auth.Authenticate, auth.Authorize)
	{
		admin.GET("/overview", handlers.AdminOverview)
		admin.GET("/agent", handlers.AgentDashboard)
	}

	router.NoRoute(routeNotFound)
	router.NoMethod(methodNotAllowed)

	// GitHub Pages hosts static files; Go also serves them during local development.
	frontendDir := os.Getenv("FRONTEND_DIR")
	if frontendDir == "" {
		frontendDir = "../frontend"
	}
	files := http.FileServer(http.Dir(frontendDir))

	return &siteHandler{api: router, files: files}
}

func routeNotFound(c *gin.Context) {
	utils.Error(c, http.StatusNotFound, "API route not found")
}

func methodNotAllowed(c *gin.Context) {
	utils.Error(c, http.StatusMethodNotAllowed, "Method not allowed")
}

type siteHandler struct {
	api   http.Handler
	files http.Handler
}

func (h *siteHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
		h.api.ServeHTTP(w, r)
		return
	}
	h.files.ServeHTTP(w, r)
}

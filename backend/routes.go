package main

import (
	"net/http"
	"os"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/jackc/pgx/v5/pgxpool"

	"portfolio/career"
	"portfolio/handlers"
	"portfolio/middleware"
	"portfolio/utils"
)

func NewRouter(send handlers.SendContactFunc) http.Handler {
	return newRouter(send, nil)
}

func newRouter(send handlers.SendContactFunc, pool *pgxpool.Pool) http.Handler {
	return newRouterWithCareer(send, pool, career.New(pool))
}

func newRouterWithCareer(send handlers.SendContactFunc, pool *pgxpool.Pool, careerService *career.Service) http.Handler {
	router := gin.New()
	router.Use(gin.Recovery())
	router.Use(middleware.CORS(os.Getenv("CONTACT_ALLOWED_ORIGIN")))
	router.HandleMethodNotAllowed = true
	router.RedirectTrailingSlash = false
	router.SetTrustedProxies(nil)

	auth := authForRouter(pool)

	api := router.Group("/api/v1")
	registerPublicRoutes(api, send)
	registerAuthRoutes(api, auth)
	registerAdminRoutes(api, auth, pool, careerService)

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

func registerPublicRoutes(api *gin.RouterGroup, send handlers.SendContactFunc) {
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

func registerAuthRoutes(api *gin.RouterGroup, auth *AuthService) {
	routes := api.Group("/auth")
	loginLimit := middleware.RateLimit(8)
	routes.POST("/login", loginLimit, auth.LoginHandler)
	routes.POST("/tab/login", loginLimit, auth.TabLoginHandler)
	routes.POST("/password/change", loginLimit, auth.ChangePasswordHandler)
	routes.POST("/password/forgot", middleware.RateLimit(3), auth.ForgotPasswordHandler)
	routes.POST("/password/reset", middleware.RateLimit(6), auth.ResetPasswordHandler)
	routes.POST("/tab/refresh", middleware.RateLimit(30), auth.RefreshTabHandler)
	routes.POST("/tab/logout", middleware.RateLimit(30), auth.EndTabHandler)
	routes.GET("/me", auth.Authenticate, auth.Me)
	routes.POST("/logout", auth.Authenticate, auth.LogoutHandler)
}

func registerAdminRoutes(api *gin.RouterGroup, auth *AuthService, pool *pgxpool.Pool, careerService *career.Service) {
	admin := api.Group("/admin")
	admin.Use(auth.Authenticate, auth.Authorize)
	admin.GET("/overview", handlers.AdminOverview)
	admin.GET("/agent", handlers.CareerDashboard(careerService))

	jobs := handlers.NewJobHandler(pool)
	admin.GET("/jobs", middleware.RateLimit(6), jobs.Search)
	admin.GET("/jobs/saved", jobs.ListSaved)
	admin.POST("/jobs/saved", jobs.Save)
	admin.POST("/jobs/saved/remove", jobs.Remove)
	handlers.RegisterCareer(admin, careerService)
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

package handlers

import (
	"net/http"
	"os"

	"github.com/gin-gonic/gin"

	"portfolio/repository"
)

func AdminOverview(c *gin.Context) {
	// Report service configuration, never credentials or signing keys.
	contactConfigured := os.Getenv("RESEND_API_KEY") != "" &&
		os.Getenv("CONTACT_FROM") != "" &&
		os.Getenv("CONTACT_TO") != ""

	c.JSON(http.StatusOK, gin.H{
		"profile_name":       repository.Profile().Name,
		"project_count":      len(repository.Projects()),
		"skill_count":        len(repository.Skills()),
		"contact_configured": contactConfigured,
	})
}

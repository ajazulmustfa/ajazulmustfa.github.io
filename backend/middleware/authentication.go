package middleware

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"portfolio/models"
	"portfolio/services"
	"portfolio/utils"
)

const claimsKey = "auth.claims"

func Authenticate(auth *services.AuthService) gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Cache-Control", "no-store")

		header := strings.Fields(c.GetHeader("Authorization"))
		if len(header) != 2 || !strings.EqualFold(header[0], "Bearer") {
			unauthorized(c)
			return
		}

		claims, err := auth.Verify(header[1])
		if err != nil {
			unauthorized(c)
			return
		}

		c.Set(claimsKey, claims)
		c.Next()
	}
}

func Claims(c *gin.Context) *models.Claims {
	value, _ := c.Get(claimsKey)
	claims, _ := value.(*models.Claims)
	return claims
}

func unauthorized(c *gin.Context) {
	c.Header("WWW-Authenticate", "Bearer")
	utils.Error(c, http.StatusUnauthorized, "Valid access token required")
}

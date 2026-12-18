package middleware

import (
	"net/http"
	"slices"

	"github.com/gin-gonic/gin"

	"portfolio/utils"
)

func Authorize(roles ...string) gin.HandlerFunc {
	return func(c *gin.Context) {
		claims := Claims(c)
		if claims == nil {
			unauthorized(c)
			return
		}
		if !slices.Contains(roles, claims.Role) {
			utils.Error(c, http.StatusForbidden, "Insufficient permissions")
			return
		}
		c.Next()
	}
}

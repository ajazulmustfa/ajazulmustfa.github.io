package middleware

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/gin-gonic/gin"

	"portfolio/utils"
)

type corsMiddleware struct {
	allowedOrigins string
}

func CORS(allowedOrigins string) gin.HandlerFunc {
	m := &corsMiddleware{allowedOrigins: allowedOrigins}
	return m.handle
}

func (m *corsMiddleware) handle(c *gin.Context) {
	origin := c.GetHeader("Origin")
	c.Writer.Header().Add("Vary", "Origin")

	if origin != "" {
		if !m.isAllowedOrigin(origin, c.Request.Host) {
			utils.Error(c, http.StatusForbidden, "Origin not allowed")
			return
		}
		c.Header("Access-Control-Allow-Origin", origin)
		c.Header("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Content-Type, Authorization")
	}

	if c.Request.Method == http.MethodOptions && origin != "" {
		c.AbortWithStatus(http.StatusNoContent)
		return
	}
	c.Next()
}

func (m *corsMiddleware) isAllowedOrigin(origin, host string) bool {
	originURL, err := url.Parse(origin)
	if err == nil && (originURL.Scheme == "http" || originURL.Scheme == "https") && originURL.Host == host {
		return true
	}
	for _, value := range strings.Split(m.allowedOrigins, ",") {
		if origin == strings.TrimSpace(value) {
			return true
		}
	}
	return false
}

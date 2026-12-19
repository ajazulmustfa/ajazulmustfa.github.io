package middleware

import (
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"portfolio/utils"
)

// RateLimit limits requests to one route per minute, per server process.
func RateLimit(maxRequests int) gin.HandlerFunc {
	var mu sync.Mutex
	var started time.Time
	var count int

	return func(c *gin.Context) {
		mu.Lock()
		if time.Since(started) >= time.Minute {
			started = time.Now()
			count = 0
		}
		if count >= maxRequests {
			mu.Unlock()
			c.Header("Retry-After", "60")
			utils.Error(c, http.StatusTooManyRequests, "Too many requests. Please try again later.")
			return
		}
		count++
		mu.Unlock()

		c.Next()
	}
}

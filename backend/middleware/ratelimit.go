package middleware

import (
	"net/http"
	"sync"
	"time"

	"github.com/gin-gonic/gin"

	"portfolio/utils"
)

type rateLimiter struct {
	mu          sync.Mutex
	started     time.Time
	count       int
	maxRequests int
}

// RateLimit limits requests to one route per minute, per server process.
func RateLimit(maxRequests int) gin.HandlerFunc {
	limiter := &rateLimiter{maxRequests: maxRequests}
	return limiter.handle
}

func (l *rateLimiter) handle(c *gin.Context) {
	l.mu.Lock()
	if time.Since(l.started) >= time.Minute {
		l.started = time.Now()
		l.count = 0
	}
	if l.count >= l.maxRequests {
		l.mu.Unlock()
		c.Header("Retry-After", "60")
		utils.Error(c, http.StatusTooManyRequests, "Too many requests. Please try again later.")
		return
	}
	l.count++
	l.mu.Unlock()

	c.Next()
}

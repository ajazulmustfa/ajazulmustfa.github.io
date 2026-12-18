package middleware

import (
	"net/http"
	"portfolio/utils"
	"sync"
	"time"
)

// A small global limit protects the email provider's quota per server process.
func ContactLimit(next http.HandlerFunc) http.HandlerFunc {
	var mu sync.Mutex
	var started time.Time
	var count int

	return func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		if time.Since(started) >= time.Minute {
			started = time.Now()
			count = 0
		}

		if count >= 5 {
			mu.Unlock()
			w.Header().Set("Retry-After", "60")
			utils.Error(w, http.StatusTooManyRequests, "Too many requests. Please try again later.")
			return
		}
		count++
		mu.Unlock()

		next(w, r)
	}
}

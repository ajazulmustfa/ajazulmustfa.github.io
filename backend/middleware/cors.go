package middleware

import (
	"net/http"
	"net/url"
	"portfolio/utils"
	"strings"
)

func CORS(next http.Handler, allowedOrigins string) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		w.Header().Add("Vary", "Origin")

		if origin != "" {
			allowed := false
			originURL, err := url.Parse(origin)
			if err == nil && (originURL.Scheme == "http" || originURL.Scheme == "https") && originURL.Host == r.Host {
				allowed = true
			}
			for _, item := range strings.Split(allowedOrigins, ",") {
				if origin == strings.TrimSpace(item) {
					allowed = true
					break
				}
			}
			if !allowed {
				utils.Error(w, http.StatusForbidden, "Origin not allowed")
				return
			}
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		}

		if r.Method == http.MethodOptions && origin != "" {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		next.ServeHTTP(w, r)
	})
}

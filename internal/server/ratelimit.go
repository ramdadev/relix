package server

import (
	"net/http"

	"golang.org/x/time/rate"
)

// newRateLimiter returns a middleware that limits requests globally.
// rps <= 0 disables rate limiting.
func newRateLimiter(rps int) func(http.HandlerFunc) http.HandlerFunc {
	if rps <= 0 {
		return func(next http.HandlerFunc) http.HandlerFunc { return next }
	}
	limiter := rate.NewLimiter(rate.Limit(rps), rps)
	return func(next http.HandlerFunc) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			if !limiter.Allow() {
				jsonError(w, "rate limit exceeded", http.StatusTooManyRequests)
				return
			}
			next(w, r)
		}
	}
}

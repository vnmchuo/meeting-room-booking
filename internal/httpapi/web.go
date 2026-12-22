package httpapi

import (
	"io/fs"
	"net/http"
	"path"
	"strings"
	"sync"
	"time"

	"github.com/vnmchuo/meeting-room-booking/internal/domain"
)

// WebRouter keeps the original API paths and mirrors the local /api proxy.
// Only unmatched browser routes on the root router get the SPA fallback.
func (a API) WebRouter(web fs.FS) http.Handler {
	login := limitLogin(a.login)
	root := a.router(login)
	proxy := http.StripPrefix("/api", a.router(login))
	root.NotFound(func(w http.ResponseWriter, r *http.Request) {
		p := r.URL.Path
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			fail(w, r, domain.ErrNotFound)
			return
		}
		if strings.HasPrefix(p, "/assets/") && path.Ext(p) != "" {
			http.ServeFileFS(w, r, web, p[1:])
			return
		}
		if p == "/assets" || strings.HasPrefix(p, "/assets/") || (p != "/index.html" && path.Ext(p) != "") {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFileFS(w, r, web, "index.html")
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		if r.URL.Path == "/api" || strings.HasPrefix(r.URL.Path, "/api/") {
			proxy.ServeHTTP(w, r)
			return
		}
		root.ServeHTTP(w, r)
	})
}

// One sliding window bounds bcrypt work on the demo instance, regardless of
// the account, route alias or client-supplied forwarding headers.
func limitLogin(next http.HandlerFunc) http.HandlerFunc {
	var mu sync.Mutex
	var attempts [10]time.Time
	oldest := 0
	allow := func() bool {
		mu.Lock()
		defer mu.Unlock()
		now := time.Now()
		if now.Sub(attempts[oldest]) < 30*time.Second {
			return false
		}
		attempts[oldest] = now
		oldest = (oldest + 1) % len(attempts)
		return true
	}
	return func(w http.ResponseWriter, r *http.Request) {
		if !allow() {
			w.Header().Set("Retry-After", "30")
			write(w, http.StatusTooManyRequests, "error", "too many login attempts")
			return
		}
		next(w, r)
	}
}

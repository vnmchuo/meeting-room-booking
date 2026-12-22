package httpapi_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/vnmchuo/meeting-room-booking/internal/app"
	"github.com/vnmchuo/meeting-room-booking/internal/httpapi"
)

func TestWebRoutes(t *testing.T) {
	web := fstest.MapFS{
		"index.html":    {Data: []byte("<html>Roomline</html>")},
		"assets/app.js": {Data: []byte("export {}")},
	}
	handler := httpapi.API{}.WebRouter(web)
	for _, tc := range []struct {
		method, path string
		status       int
		content      string
	}{
		{"GET", "/", 200, "text/html"},
		{"GET", "/dashboard/today", 200, "text/html"},
		{"GET", "/assets/app.js", 200, "text/javascript"},
		{"GET", "/assets/missing.js", 404, "text/plain"},
		{"GET", "/assets/", 404, "text/plain"},
		{"GET", "/.env", 404, "text/plain"},
		{"GET", "/api", 404, "application/json"},
		{"GET", "/api/unknown", 404, "application/json"},
		{"POST", "/dashboard", 404, "application/json"},
		{"GET", "/api/login", 405, "application/json"},
		{"GET", "/api/me", 401, "application/json"},
		{"GET", "/rooms", 401, "application/json"},
	} {
		r := httptest.NewRequest(tc.method, tc.path, nil)
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		if w.Code != tc.status || !strings.HasPrefix(w.Header().Get("Content-Type"), tc.content) {
			t.Errorf("%s %s got %d %q", tc.method, tc.path, w.Code, w.Body.String())
		}
		if w.Header().Get("Content-Security-Policy") == "" || w.Header().Get("X-Content-Type-Options") != "nosniff" {
			t.Errorf("missing security headers for %s", tc.path)
		}
	}
}

func TestDemoLoginBudgetSharedAcrossPaths(t *testing.T) {
	handler := httpapi.API{}.WebRouter(fstest.MapFS{})
	results := make(chan int, 20)
	for i := range 20 {
		go func() {
			path := []string{"/login", "/api/login"}[i%2]
			w := httptest.NewRecorder()
			handler.ServeHTTP(w, httptest.NewRequest("POST", path, nil))
			if w.Code == 429 && w.Header().Get("Retry-After") != "30" {
				t.Error("missing retry interval")
			}
			results <- w.Code
		}()
	}
	counts := make(map[int]int)
	for range 20 {
		counts[<-results]++
	}
	if counts[400] != 10 || counts[429] != 10 {
		t.Errorf("unexpected login responses %v", counts)
	}
}

func TestHealthDependsOnDatabase(t *testing.T) {
	store := testDatabase(t)
	handler := httpapi.API{Service: app.Service{Store: store}}.Router()
	check := func(status int, body string) {
		t.Helper()
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/healthz", nil))
		if w.Code != status || strings.TrimSpace(w.Body.String()) != body {
			t.Errorf("got %d %q", w.Code, w.Body.String())
		}
	}
	check(200, `{"data":"ok"}`)
	store.DB.Close()
	check(503, `{"error":"unavailable"}`)
}

package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/vnmchuo/meeting-room-booking/internal/app"
	"github.com/vnmchuo/meeting-room-booking/internal/domain"
)

type API struct{ Service app.Service }
type endpoint func(http.ResponseWriter, *http.Request, domain.User) error

func (a API) Router() http.Handler {
	return a.router(a.login)
}

func (a API) router(login http.HandlerFunc) *chi.Mux {
	r := chi.NewRouter()
	r.Use(func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ctx, cancel := context.WithTimeout(r.Context(), 12*time.Second)
			defer cancel()
			next.ServeHTTP(w, r.WithContext(ctx))
		})
	})
	r.NotFound(func(w http.ResponseWriter, r *http.Request) { fail(w, r, domain.ErrNotFound) })
	r.MethodNotAllowed(func(w http.ResponseWriter, r *http.Request) { write(w, 405, "error", "method not allowed") })
	r.Get("/healthz", a.health)
	r.Post("/login", login)
	r.Get("/me", a.auth(false, func(w http.ResponseWriter, r *http.Request, u domain.User) error { return ok(w, u) }))
	a.routes(r)
	return r
}

func (a API) health(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
	defer cancel()
	if err := a.Service.Store.DB.Ping(ctx); err != nil {
		write(w, http.StatusServiceUnavailable, "error", "unavailable")
		return
	}
	write(w, http.StatusOK, "data", "ok")
}

func (a API) auth(admin bool, next endpoint) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		raw, found := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		u, err := a.Service.Verify(raw)
		if !found || err != nil {
			fail(w, r, domain.ErrUnauthorized)
			return
		}
		if admin && !u.Admin {
			fail(w, r, domain.ErrForbidden)
			return
		}
		if err := next(w, r, u); err != nil {
			fail(w, r, err)
		}
	}
}

func (a API) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decode(w, r, &in); err != nil {
		fail(w, r, err)
		return
	}
	token, err := a.Service.Login(r.Context(), in.Email, in.Password)
	if err != nil {
		fail(w, r, err)
		return
	}
	write(w, 200, "data", map[string]string{"token": token})
}

func decode(w http.ResponseWriter, r *http.Request, v any) error {
	typ, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || typ != "application/json" {
		return domain.ErrInvalid
	}
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384))
	d.DisallowUnknownFields()
	if d.Decode(v) != nil || d.Decode(new(any)) != io.EOF {
		return domain.ErrInvalid
	}
	return nil
}

func ok(w http.ResponseWriter, v any) error { write(w, 200, "data", v); return nil }
func write(w http.ResponseWriter, status int, key string, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	if err := json.NewEncoder(w).Encode(map[string]any{key: v}); err != nil {
		slog.Warn("response write failed")
	}
}

func fail(w http.ResponseWriter, r *http.Request, err error) {
	for target, status := range map[error]int{domain.ErrInvalid: 400, domain.ErrUnauthorized: 401, domain.ErrForbidden: 403, domain.ErrNotFound: 404, domain.ErrConflict: 409} {
		if errors.Is(err, target) {
			write(w, status, "error", target.Error())
			return
		}
	}
	var dbErr interface{ SQLState() string }
	var state string
	if errors.As(err, &dbErr) {
		state = dbErr.SQLState()
	}
	log := slog.With("method", r.Method, "route", chi.RouteContext(r.Context()).RoutePattern(),
		"type", fmt.Sprintf("%T", err), "sqlstate", state)
	if state == "55P03" || state == "57014" || errors.Is(err, context.DeadlineExceeded) || errors.Is(r.Context().Err(), context.DeadlineExceeded) {
		log.Warn("request timed out")
		write(w, http.StatusGatewayTimeout, "error", "request timed out")
		return
	}
	log.Error("request failed")
	write(w, 500, "error", "internal error")
}

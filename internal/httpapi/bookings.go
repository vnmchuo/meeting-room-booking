package httpapi

import (
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/vnmchuo/meeting-room-booking/internal/domain"
)

func (a API) routes(r chi.Router) {
	r.Get("/admin/reports/rooms", a.auth(true, a.report))
	r.Get("/rooms", a.auth(false, a.rooms))
	r.Get("/rooms/available", a.auth(false, a.rooms))
	r.Post("/rooms", a.auth(true, a.saveRoom))
	r.Put("/rooms/{id}", a.auth(true, a.saveRoom))
	r.Delete("/rooms/{id}", a.auth(true, a.retire))
	r.Get("/notifications", a.auth(false, a.notifications))
	r.Post("/bookings/{id}/check-in", a.auth(false, a.checkIn))
	r.Get("/bookings", a.auth(false, a.history))
	r.Post("/bookings", a.auth(false, a.create))
	r.Put("/bookings/{id}", a.auth(false, a.edit))
	r.Delete("/bookings/{id}", a.auth(false, a.edit))
}

func resourceID(r *http.Request) (int64, error) {
	id, err := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if err != nil || id < 1 {
		return 0, domain.ErrInvalid
	}
	return id, nil
}

func number(q url.Values, key string, def, min, max int) (int, error) {
	if !q.Has(key) {
		return def, nil
	}
	n, err := strconv.Atoi(q.Get(key))
	if err != nil || n < min || n > max {
		return 0, domain.ErrInvalid
	}
	return n, nil
}

func page(r *http.Request, extra ...string) (domain.Page, error) {
	var p domain.Page
	q, err := url.ParseQuery(r.URL.RawQuery)
	if err != nil {
		return p, domain.ErrInvalid
	}
	allowed := map[string]bool{"limit": true, "offset": true}
	for _, k := range extra {
		allowed[k] = true
	}
	for k, v := range q {
		if !allowed[k] || len(v) != 1 {
			return p, domain.ErrInvalid
		}
	}
	p.Limit, err = number(q, "limit", 50, 1, 100)
	if err != nil {
		return p, err
	}
	p.Offset, err = number(q, "offset", 0, 0, 1000000)
	return p, err
}

func (a API) rooms(w http.ResponseWriter, r *http.Request, u domain.User) error {
	q := r.URL.Query()
	keys := []string{"capacity"}
	var window *domain.Window
	if r.URL.Path == "/rooms/available" {
		keys = append(keys, "starts_at", "ends_at")
		start, e1 := time.Parse(time.RFC3339, q.Get("starts_at"))
		end, e2 := time.Parse(time.RFC3339, q.Get("ends_at"))
		window = &domain.Window{Start: start, End: end}
		if e1 != nil || e2 != nil || !window.Valid() {
			return domain.ErrInvalid
		}
	}
	p, err := page(r, keys...)
	if err != nil {
		return err
	}
	minCap, err := number(q, "capacity", 1, 1, 10000)
	if err != nil {
		return err
	}
	rooms, err := a.Service.Store.Rooms(r.Context(), window, minCap, p)
	if err != nil {
		return err
	}
	return ok(w, rooms)
}

func (a API) saveRoom(w http.ResponseWriter, r *http.Request, u domain.User) error {
	var in domain.RoomInput
	if err := decode(w, r, &in); err != nil {
		return err
	}
	var id int64
	var err error
	if r.Method == http.MethodPut {
		id, err = resourceID(r)
		if err != nil {
			return err
		}
	}
	room, err := a.Service.Store.SaveRoom(r.Context(), id, in)
	if err != nil {
		return err
	}
	if id == 0 {
		write(w, 201, "data", room)
		return nil
	}
	return ok(w, room)
}

func (a API) retire(w http.ResponseWriter, r *http.Request, u domain.User) error {
	id, err := resourceID(r)
	if err != nil {
		return err
	}
	if err := a.Service.Store.Retire(r.Context(), id); err != nil {
		return err
	}
	return ok(w, map[string]int64{"id": id})
}

func (a API) history(w http.ResponseWriter, r *http.Request, u domain.User) error {
	p, err := page(r)
	if err != nil {
		return err
	}
	bookings, err := a.Service.Store.History(r.Context(), u, p)
	if err != nil {
		return err
	}
	return ok(w, bookings)
}

func (a API) create(w http.ResponseWriter, r *http.Request, u domain.User) error {
	var in domain.CreateRequest
	if err := decode(w, r, &in); err != nil {
		return err
	}
	bookings, err := a.Service.Create(r.Context(), u, in)
	if err != nil {
		return err
	}
	write(w, 201, "data", bookings)
	return nil
}

func (a API) edit(w http.ResponseWriter, r *http.Request, u domain.User) error {
	id, err := resourceID(r)
	if err != nil {
		return err
	}
	var in *domain.Details
	if r.Method == http.MethodPut {
		in = new(domain.Details)
		if err := decode(w, r, in); err != nil {
			return err
		}
	}
	b, err := a.Service.Edit(r.Context(), u, id, in)
	if err != nil {
		return err
	}
	return ok(w, b)
}

func (a API) checkIn(w http.ResponseWriter, r *http.Request, u domain.User) error {
	id, err := resourceID(r)
	if err != nil {
		return err
	}
	b, err := a.Service.CheckIn(r.Context(), u, id)
	if err != nil {
		return err
	}
	return ok(w, b)
}

func (a API) notifications(w http.ResponseWriter, r *http.Request, u domain.User) error {
	p, err := page(r)
	if err != nil {
		return err
	}
	items, err := a.Service.Store.Inbox(r.Context(), u.ID, p)
	if err != nil {
		return err
	}
	return ok(w, items)
}

func (a API) report(w http.ResponseWriter, r *http.Request, u domain.User) error {
	p, err := page(r)
	if err != nil {
		return err
	}
	to := time.Now().UTC().Truncate(time.Microsecond)
	from := to.Add(-30 * 24 * time.Hour)
	rooms, err := a.Service.Store.Usage(r.Context(), from, to, p)
	if err != nil {
		return err
	}
	return ok(w, map[string]any{"from": from, "to": to, "rooms": rooms})
}

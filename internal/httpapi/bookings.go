package httpapi

import (
	"net/http"
	"net/url"
	"regexp"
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

// Check the wire format first. time.Parse accepts offsets like +24:00 and
// silently truncates long fractions. PostgreSQL stores microseconds.
var instant = regexp.MustCompile("^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}([.][0-9]{1,6})?(Z|[+-]([01][0-9]|2[0-3]):[0-5][0-9])$")

func parseWindow(start, end string) (domain.Window, error) {
	if !instant.MatchString(start) || !instant.MatchString(end) {
		return domain.Window{}, domain.ErrInvalid
	}
	from, startErr := time.Parse(time.RFC3339, start)
	to, endErr := time.Parse(time.RFC3339, end)
	w := domain.Window{Start: from, End: to}
	if startErr != nil || endErr != nil || !w.Valid() {
		return domain.Window{}, domain.ErrInvalid
	}
	return w, nil
}

type bookingInput struct {
	RoomID int64  `json:"room_id"`
	Title  string `json:"title"`
	Start  string `json:"starts_at"`
	End    string `json:"ends_at"`
}

func (in bookingInput) details() (domain.Details, error) {
	w, err := parseWindow(in.Start, in.End)
	return domain.Details{RoomID: in.RoomID, Title: in.Title, Window: w}, err
}

func (a API) rooms(w http.ResponseWriter, r *http.Request, u domain.User) error {
	q := r.URL.Query()
	keys := []string{"capacity"}
	var window *domain.Window
	if r.URL.Path == "/rooms/available" {
		keys = append(keys, "starts_at", "ends_at")
		w, err := parseWindow(q.Get("starts_at"), q.Get("ends_at"))
		if err != nil {
			return err
		}
		window = &w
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
	var in struct {
		bookingInput
		Recurrence *domain.Recurrence `json:"recurrence"`
	}
	if err := decode(w, r, &in); err != nil {
		return err
	}
	details, err := in.details()
	if err != nil {
		return err
	}
	bookings, err := a.Service.Create(r.Context(), u, domain.CreateRequest{Details: details, Recurrence: in.Recurrence})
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
		var input bookingInput
		if err := decode(w, r, &input); err != nil {
			return err
		}
		details, err := input.details()
		if err != nil {
			return err
		}
		in = &details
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

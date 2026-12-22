package domain

import (
	"strings"
	"time"
	"unicode/utf8"
)

type RoomInput struct {
	Name     string `json:"name"`
	Capacity int    `json:"capacity"`
}

func (r *RoomInput) Validate() error {
	r.Name = strings.TrimSpace(r.Name)
	if r.Name == "" || strings.ContainsRune(r.Name, 0) || utf8.RuneCountInString(r.Name) > 100 || r.Capacity < 1 || r.Capacity > 10000 {
		return ErrInvalid
	}
	return nil
}

type Room struct {
	ID int64 `json:"id"`
	RoomInput
	Active bool `json:"active"`
}

type Window struct {
	Start time.Time `json:"starts_at"`
	End   time.Time `json:"ends_at"`
}

func (w Window) Valid() bool {
	return w.Start.Year() >= 1 && w.End.Year() <= 9998 && w.Start.Before(w.End) && w.End.Sub(w.Start) <= 24*time.Hour &&
		w.Start.Nanosecond()%1000 == 0 && w.End.Nanosecond()%1000 == 0
}

type Details struct {
	RoomID int64  `json:"room_id"`
	Title  string `json:"title"`
	Window
}

func (d *Details) Validate(now time.Time) error {
	d.Title = strings.TrimSpace(d.Title)
	if d.RoomID <= 0 || d.Title == "" || strings.ContainsRune(d.Title, 0) || utf8.RuneCountInString(d.Title) > 150 || !d.Valid() || !d.Start.After(now) {
		return ErrInvalid
	}
	return nil
}

type Booking struct {
	ID     int64 `json:"id"`
	UserID int64 `json:"user_id"`
	Details
	Status   string  `json:"status"`
	SeriesID *string `json:"series_id,omitempty"`
	Revision int     `json:"revision"`
}

func (b Booking) CanEdit(actor User, now time.Time) error {
	if actor.ID != b.UserID && !actor.Admin {
		return ErrForbidden
	}
	if b.Status != "confirmed" || !now.Before(b.Start) {
		return ErrConflict
	}
	return nil
}

type Page struct{ Limit, Offset int }

type CreateRequest struct {
	Details
	Recurrence *Recurrence `json:"recurrence,omitempty"`
}

type Recurrence struct {
	Frequency string `json:"frequency"`
	Count     int    `json:"count"`
}

func (r CreateRequest) Occurrences(now time.Time) ([]Details, error) {
	if err := r.Details.Validate(now); err != nil {
		return nil, err
	}
	if r.Recurrence == nil {
		return []Details{r.Details}, nil
	}
	rule := r.Recurrence
	if rule.Count < 2 || rule.Count > 52 {
		return nil, ErrInvalid
	}
	step := 24 * time.Hour
	switch rule.Frequency {
	case "weekly":
		step *= 7
	case "daily":
	default:
		return nil, ErrInvalid
	}
	items := make([]Details, rule.Count)
	for i := range items {
		d := r.Details
		d.Start = d.Start.Add(time.Duration(i) * step)
		d.End = d.End.Add(time.Duration(i) * step)
		if !d.Valid() {
			return nil, ErrInvalid
		}
		items[i] = d
	}
	return items, nil
}

func (b *Booking) CheckIn(u User, now time.Time, grace time.Duration) error {
	if b.UserID != u.ID && !u.Admin {
		return ErrForbidden
	}
	if b.Status != "confirmed" || now.Before(b.Start) || !now.Before(b.End) || !now.Before(b.Start.Add(grace)) {
		return ErrConflict
	}
	b.Status = "checked_in"
	return nil
}

type Notification struct {
	ID        int64     `json:"id"`
	BookingID int64     `json:"booking_id"`
	Event     string    `json:"event"`
	Revision  int       `json:"revision"`
	StartsAt  time.Time `json:"starts_at"`
	CreatedAt time.Time `json:"created_at"`
}

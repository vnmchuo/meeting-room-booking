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

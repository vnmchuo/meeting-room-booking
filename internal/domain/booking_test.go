package domain

import (
	"testing"
	"time"
)

func TestCanEdit(t *testing.T) {
	now := time.Now()
	b := Booking{UserID: 1, Status: "confirmed", Details: Details{Window: Window{Start: now.Add(time.Hour)}}}
	for _, tc := range []struct {
		user User
		at   time.Time
		want error
	}{
		{User{ID: 1}, now, nil}, {User{ID: 2}, now, ErrForbidden}, {User{Admin: true}, now, nil}, {User{ID: 1}, b.Start, ErrConflict},
	} {
		if got := b.CanEdit(tc.user, tc.at); got != tc.want {
			t.Errorf("%+v got %v", tc, got)
		}
	}
}

func TestSeries(t *testing.T) {
	now := time.Now().UTC().Truncate(time.Second)
	req := CreateRequest{Details: Details{RoomID: 1, Title: "test", Window: Window{now.Add(time.Hour), now.Add(2 * time.Hour)}}, Recurrence: &Recurrence{"weekly", 52}}
	items, err := req.Occurrences(now)
	if err != nil || len(items) != 52 || items[51].Start.Sub(items[0].Start) != 51*7*24*time.Hour {
		t.Fatal("weekly expansion", err)
	}
	for _, rule := range []Recurrence{{"daily", 1}, {"weekly", 53}, {"yearly", 3}} {
		req.Recurrence = &rule
		if _, err := req.Occurrences(now); err != ErrInvalid {
			t.Errorf("accepted %+v", rule)
		}
	}
}

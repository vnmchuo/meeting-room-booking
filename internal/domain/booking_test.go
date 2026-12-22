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

func TestCheckInBounds(t *testing.T) {
	start := time.Now()
	for _, tc := range []struct {
		at, end time.Duration
		want    error
	}{
		{-1, time.Hour, ErrConflict}, {0, time.Hour, nil}, {10*time.Minute - 1, time.Hour, nil},
		{10 * time.Minute, time.Hour, ErrConflict}, {time.Minute, time.Minute, ErrConflict},
	} {
		b := Booking{UserID: 1, Status: "confirmed", Details: Details{Window: Window{start, start.Add(tc.end)}}}
		if got := b.CheckIn(User{ID: 1}, start.Add(tc.at), 10*time.Minute); got != tc.want {
			t.Errorf("%+v got %v", tc, got)
		}
		if tc.want == nil && b.CheckIn(User{ID: 1}, start.Add(tc.at), 10*time.Minute) != ErrConflict {
			t.Error("accepted repeated check-in")
		}
	}
}

func TestInvalidWindows(t *testing.T) {
	now := time.Now().Truncate(time.Second)
	for _, w := range []Window{{now, now}, {now, now.Add(-time.Second)}, {now, now.Add(25 * time.Hour)}, {now, now.Add(1)}} {
		if w.Valid() {
			t.Errorf("accepted %+v", w)
		}
	}
}

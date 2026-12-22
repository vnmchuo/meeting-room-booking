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

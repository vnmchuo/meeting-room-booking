package httpapi_test

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/vnmchuo/meeting-room-booking/internal/app"
	"github.com/vnmchuo/meeting-room-booking/internal/domain"
	"github.com/vnmchuo/meeting-room-booking/internal/httpapi"
	"github.com/vnmchuo/meeting-room-booking/internal/postgres"
)

func fixture(t *testing.T) (postgres.Store, client) {
	t.Helper()
	store, password := setup(t)
	svc := app.Service{Store: store, Key: []byte(rand.Text() + rand.Text()), Grace: 10 * time.Minute, ReminderLead: 15 * time.Minute}
	public := client{router: httpapi.API{Service: svc}.Router()}
	return store, public.login(t, "alex", password.user)
}

func bodyAt(start time.Time) string {
	return fmt.Sprintf(`{"room_id":1,"title":"Meeting","starts_at":%q,"ends_at":%q}`,
		start.UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano),
		start.Add(time.Hour).UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano))
}

func holdLock(t *testing.T, store postgres.Store, query string) pgx.Tx {
	t.Helper()
	tx, err := store.DB.Begin(t.Context())
	must(t, err)
	t.Cleanup(func() { _ = tx.Rollback(context.Background()) })
	_, err = tx.Exec(t.Context(), query)
	must(t, err)
	return tx
}

// Observe the actual waiter before crossing a time boundary. A scheduling delay
// that prevents the request from reaching the lock must fail the test.
func waitForBlock(t *testing.T, tx pgx.Tx) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Second)
	defer cancel()
	for {
		var blocked bool
		must(t, tx.QueryRow(ctx, `SELECT EXISTS (SELECT FROM pg_locks
			WHERE NOT granted AND pg_backend_pid()=ANY(pg_blocking_pids(pid)))`).Scan(&blocked))
		if blocked {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestBookingDeadlines(t *testing.T) {
	store, alex := fixture(t)
	ctx := t.Context()
	const roomLock = "SELECT id FROM rooms WHERE id=1 FOR UPDATE"
	const eventLock = "LOCK TABLE notifications IN ACCESS EXCLUSIVE MODE"
	for _, tc := range []struct {
		name, lock, method string
		originalExpires    bool
		want               int
	}{
		{"create waiting for room", roomLock, "POST", false, 400},
		{"edit waiting for destination", roomLock, "PUT", false, 400},
		{"create waiting for event", eventLock, "POST", false, 400},
		{"original starts during edit", eventLock, "PUT", true, 409},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// Keep cases independent, including the original-start case.
			_, err := store.DB.Exec(ctx, "TRUNCATE notifications, bookings")
			must(t, err)
			start := time.Now().Add(time.Second)
			original := start.Add(2 * time.Hour)
			if tc.originalExpires {
				original, start = start, original
			}
			path := "/bookings"
			if tc.method == "PUT" {
				var rows []domain.Booking
				must(t, json.Unmarshal(alex.expect(t, 201, "POST", path, bodyAt(original)), &rows))
				path += fmt.Sprintf("/%d", rows[0].ID)
			}
			before := alex.expect(t, 200, "GET", "/bookings", "")
			events := alex.expect(t, 200, "GET", "/notifications", "")
			tx := holdLock(t, store, tc.lock)
			done := make(chan *httptest.ResponseRecorder, 1)
			go func() { done <- alex.request(tc.method, path, bodyAt(start)) }()
			waitForBlock(t, tx)
			deadline := start
			if tc.originalExpires {
				deadline = original
			}
			time.Sleep(time.Until(deadline))
			must(t, tx.Commit(ctx))
			if w := <-done; w.Code != tc.want {
				t.Fatalf("got %d, want %d: %s", w.Code, tc.want, w.Body)
			}
			if string(before) != string(alex.expect(t, 200, "GET", "/bookings", "")) ||
				string(events) != string(alex.expect(t, 200, "GET", "/notifications", "")) {
				t.Fatal("expired mutation persisted a booking or event")
			}
		})
	}
}

func TestBlockedMutationTimeout(t *testing.T) {
	store, alex := fixture(t)
	// Block the second write so a timeout must undo the first one.
	tx := holdLock(t, store, "LOCK TABLE notifications IN ACCESS EXCLUSIVE MODE")
	done := make(chan *httptest.ResponseRecorder, 1)
	go func() { done <- alex.request("POST", "/bookings", bodyAt(time.Now().Add(time.Hour))) }()
	waitForBlock(t, tx)
	select {
	case w := <-done:
		if w.Code != 504 || w.Body.String() != "{\"error\":\"request timed out\"}\n" {
			t.Fatalf("unexpected response %d: %s", w.Code, w.Body)
		}
	case <-time.After(7 * time.Second):
		t.Fatal("request outlived database lock deadline")
	}
	must(t, tx.Commit(t.Context()))
	for _, path := range []string{"/bookings", "/notifications"} {
		if got := string(alex.expect(t, 200, "GET", path, "")); got != "[]" {
			t.Fatalf("timeout left rows in %s: %s", path, got)
		}
	}
}

func TestImmediateReminders(t *testing.T) {
	store, alex := fixture(t)
	ctx := t.Context()
	near := time.Now().Add(10 * time.Second)
	var rows []domain.Booking
	must(t, json.Unmarshal(alex.expect(t, 201, "POST", "/bookings", bodyAt(near)), &rows))
	path := fmt.Sprintf("/bookings/%d", rows[0].ID)
	check := func(want string) {
		t.Helper()
		var got string
		must(t, store.DB.QueryRow(ctx, "SELECT string_agg(revision::text,',' ORDER BY revision) FROM notifications WHERE event='reminder'").Scan(&got))
		if got != want {
			t.Fatalf("reminder revisions %q, want %q", got, want)
		}
	}
	check("1")
	alex.expect(t, 200, "PUT", path, bodyAt(near.Add(time.Hour)))
	check("1")
	alex.expect(t, 200, "PUT", path, bodyAt(near.Add(time.Minute)))
	check("1,3")
	for range 2 {
		must(t, store.ProcessDue(ctx, time.Now(), 10*time.Minute, 15*time.Minute))
	}
	check("1,3")

	// Reject only reminders. Both the ordinary event and booking must roll back.
	_, err := store.DB.Exec(ctx, "ALTER TABLE notifications ADD CONSTRAINT reject_reminder CHECK (event <> 'reminder') NOT VALID")
	must(t, err)
	before := alex.expect(t, 200, "GET", "/bookings", "")
	events := alex.expect(t, 200, "GET", "/notifications", "")
	alex.expect(t, 500, "PUT", path, bodyAt(near.Add(2*time.Minute)))
	otherRoom := strings.Replace(bodyAt(near.Add(3*time.Minute)), `"room_id":1`, `"room_id":2`, 1)
	alex.expect(t, 500, "POST", "/bookings", otherRoom)
	if string(before) != string(alex.expect(t, 200, "GET", "/bookings", "")) ||
		string(events) != string(alex.expect(t, 200, "GET", "/notifications", "")) {
		t.Fatal("reminder failure changed bookings or events")
	}
}

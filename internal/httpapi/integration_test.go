package httpapi_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/vnmchuo/meeting-room-booking/internal/app"
	"github.com/vnmchuo/meeting-room-booking/internal/domain"
	"github.com/vnmchuo/meeting-room-booking/internal/httpapi"
	"github.com/vnmchuo/meeting-room-booking/internal/postgres"
)

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func testDatabase(t *testing.T) postgres.Store {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("set TEST_DATABASE_URL to run PostgreSQL tests")
	}
	ctx := t.Context()
	admin, err := pgxpool.New(ctx, dsn)
	must(t, err)
	t.Cleanup(admin.Close)
	// Extensions belong to the whole database. Never share one with another test run.
	name := "booking_test_" + strings.ToLower(rand.Text())
	_, err = admin.Exec(ctx, "CREATE DATABASE "+name+" TEMPLATE template0")
	must(t, err)
	t.Cleanup(func() {
		cleanup, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if _, err := admin.Exec(cleanup, "DROP DATABASE "+name); err != nil {
			t.Error(err)
		}
	})
	cfg, err := pgxpool.ParseConfig(dsn)
	must(t, err)
	cfg.ConnConfig.Database = name
	pool, err := postgres.NewPool(ctx, cfg)
	must(t, err)
	t.Cleanup(pool.Close)
	return postgres.Store{DB: pool}
}

func TestIndependentDatabases(t *testing.T) {
	survivor := testDatabase(t)
	t.Run("concurrent migrations", func(t *testing.T) {
		other := testDatabase(t)
		ctx := t.Context()
		results := make(chan error, 2)
		for _, store := range []postgres.Store{survivor, other} {
			go func() { results <- store.Migrate(ctx) }()
		}
		for range 2 {
			if err := <-results; err != nil {
				t.Error(err)
			}
		}
	})
	// The child database has been dropped. Verify enforcement, not just catalog entries.
	ctx := t.Context()
	_, err := survivor.DB.Exec(ctx, "INSERT INTO users(email,password_hash) VALUES ('test@example.com','unused'); INSERT INTO rooms(name,capacity) VALUES ('test',1)")
	must(t, err)
	const insert = "INSERT INTO bookings(room_id,user_id,title,starts_at,ends_at) VALUES (1,1,'test',now(),now()+interval '1 hour')"
	_, err = survivor.DB.Exec(ctx, insert)
	must(t, err)
	_, err = survivor.DB.Exec(ctx, insert)
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != "23P01" || pgErr.ConstraintName != "room_overlap" {
		t.Fatalf("missing overlap protection after cleanup: %v", err)
	}
}

type credentials struct{ user, admin string }

func setup(t *testing.T) (postgres.Store, credentials) {
	t.Helper()
	store := testDatabase(t)
	ctx := t.Context()
	password := credentials{rand.Text(), rand.Text()}
	for range 2 {
		must(t, store.Migrate(ctx))
		must(t, store.Seed(ctx, password.user, password.admin))
	}
	return store, password
}

type client struct {
	router http.Handler
	token  string
}

func (c client) request(method, path, body string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if c.token != "" {
		r.Header.Set("Authorization", "Bearer "+c.token)
	}
	r.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	c.router.ServeHTTP(w, r)
	return w
}

func (c client) expect(t *testing.T, status int, method, path, body string) json.RawMessage {
	t.Helper()
	w := c.request(method, path, body)
	if w.Code != status {
		t.Fatalf("%s %s: got %d want %d: %s", method, path, w.Code, status, w.Body)
	}
	var envelope struct {
		Data  json.RawMessage
		Error string
	}
	must(t, json.Unmarshal(w.Body.Bytes(), &envelope))
	if status >= 400 && envelope.Error == "" {
		t.Error("missing error")
	}
	return envelope.Data
}

func (c client) login(t *testing.T, name, password string) client {
	t.Helper()
	body := fmt.Sprintf(`{"email":"%s@example.com","password":%q}`, name, password)
	var auth struct{ Token string }
	must(t, json.Unmarshal(c.expect(t, 200, "POST", "/login", body), &auth))
	return client{c.router, auth.Token}
}

func TestAPI(t *testing.T) {
	store, password := setup(t)
	svc := app.Service{Store: store, Key: []byte(rand.Text() + rand.Text()), Grace: 10 * time.Minute, ReminderLead: 15 * time.Minute}
	public := client{router: httpapi.API{Service: svc}.Router()}
	alex := public.login(t, "alex", password.user)
	sam := public.login(t, "sam", password.user)
	admin := public.login(t, "admin", password.admin)
	ctx := t.Context()
	start := time.Now().UTC().Truncate(time.Second).Add(time.Hour)
	payload := func(room int, at time.Time, extra string) string {
		return fmt.Sprintf(`{"room_id":%d,"title":"Meeting","starts_at":%q,"ends_at":%q%s}`, room, at.Format(time.RFC3339), at.Add(time.Hour).Format(time.RFC3339), extra)
	}
	t.Run("admin room report", func(t *testing.T) {
		const path = "/admin/reports/rooms"
		alex.expect(t, 403, "GET", path, "")
		// Build a deterministic past window. Include one cancelled meeting and a quiet room.
		_, err := store.DB.Exec(ctx, `INSERT INTO bookings(user_id,room_id,title,starts_at,ends_at,status)
 VALUES (1,1,'attended',now()-interval '26 hours',now()-interval '2 hours','checked_in'),
        (1,1,'unused',now()-interval '2 hours',now()-interval '1 hour','released'),
        (1,1,'cancelled',now()-interval '4 hours',now()-interval '3 hours','cancelled')`)
		must(t, err)
		var report struct{ Rooms []postgres.RoomUsage }
		must(t, json.Unmarshal(admin.expect(t, 200, "GET", path, ""), &report))
		if len(report.Rooms) != 2 || report.Rooms[0].NoShows != 1 || report.Rooms[0].Utilization != 3.33 || report.Rooms[1].Utilization != 0 {
			t.Fatal(report)
		}
	})
	t.Run("timestamp and request contract", func(t *testing.T) {
		at := start.Format("2006-01-02T15:04:05")
		end := start.Add(time.Hour).Format(time.RFC3339)
		for _, suffix := range []string{"+24:00", "-03:60", ".1234567Z", ".0000000001Z", ",5Z", ""} {
			bad := at + suffix
			body := strings.Replace(payload(1, start, ""), start.Format(time.RFC3339), bad, 1)
			alex.expect(t, 400, "POST", "/bookings", body)
			alex.expect(t, 400, "PUT", "/bookings/1", body)
			alex.expect(t, 400, "GET", "/rooms/available?starts_at="+url.QueryEscape(bad)+"&ends_at="+end, "")
		}
		alex.expect(t, 200, "GET", "/rooms/available?starts_at="+url.QueryEscape(at+".123456+00:00")+"&ends_at="+end, "")
		alex.expect(t, 400, "PUT", "/bookings/1", payload(1, start, `,"recurrence":null`))
		alex.expect(t, 400, "POST", "/bookings", payload(1, start, `,"unknown":1`))
	})
	t.Run("access and input", func(t *testing.T) {
		public.expect(t, 401, "GET", "/rooms", "")
		for email, wrong := range map[string]string{"admin": password.user, "alex": password.admin} {
			public.expect(t, 401, "POST", "/login", fmt.Sprintf(`{"email":"%s@example.com","password":%q}`, email, wrong))
		}
		public.expect(t, 401, "POST", "/login", `{"email":"alex@example.com","password":"incorrect"}`)
		alex.expect(t, 403, "POST", "/rooms", "{}")
		alex.expect(t, 403, "DELETE", "/rooms/1", "")
		alex.expect(t, 400, "GET", "/rooms/available?starts_at=no", "")
		alex.expect(t, 400, "GET", "/bookings?limit=-1", "")
		alex.expect(t, 400, "GET", "/bookings?offset=1&offset=2", "")
		alex.expect(t, 400, "DELETE", "/bookings/-1", "")
		for _, bad := range []string{"{", "{}{}", payload(1, start, ",\"user_id\":2"), payload(1, start.Add(-2*time.Hour), ""), payload(1, start, `,"recurrence":{"count":55,"frequency":"daily"}`)} {
			alex.expect(t, 400, "POST", "/bookings", bad)
		}
		admin.expect(t, 400, "POST", "/rooms", `{"name":" ","capacity":4}`)
		room := admin.expect(t, 201, "POST", "/rooms", `{"name":"Mars","capacity":3}`)
		var created domain.Room
		must(t, json.Unmarshal(room, &created))
		path := fmt.Sprintf("/rooms/%d", created.ID)
		admin.expect(t, 200, "PUT", path, `{"name":"Mars 2","capacity":5}`)
		admin.expect(t, 200, "DELETE", path, "")
		alex.expect(t, 404, "POST", "/bookings", payload(int(created.ID), start, ""))
	})
	t.Run("concurrent writes and ownership", func(t *testing.T) {
		const n = 12
		gate := make(chan struct{})
		results := make(chan *httptest.ResponseRecorder, n)
		body := payload(1, start, "")
		for range n {
			go func() { <-gate; results <- alex.request("POST", "/bookings", body) }()
		}
		close(gate)
		created := 0
		for range n {
			w := <-results
			switch w.Code {
			case 201:
				created++
			case 409:
			default:
				t.Errorf("unexpected %d: %s", w.Code, w.Body)
			}
		}
		if created != 1 {
			t.Fatalf("got %d successes", created)
		}
		var bookings []domain.Booking
		must(t, json.Unmarshal(alex.expect(t, 200, "GET", "/bookings", ""), &bookings))
		if len(bookings) != 1 {
			t.Fatal(bookings)
		}
		path := "/bookings/" + strconv.FormatInt(bookings[0].ID, 10)
		for _, p := range []string{"/bookings", "/notifications"} {
			if string(sam.expect(t, 200, "GET", p, "")) != "[]" {
				t.Errorf("leaked %s", p)
			}
		}
		sam.expect(t, 403, "PUT", path, body)
		sam.expect(t, 403, "DELETE", path, "")
		sam.expect(t, 403, "POST", path+"/check-in", "")
		alex.expect(t, 409, "POST", path+"/check-in", "")
		admin.expect(t, 409, "DELETE", "/rooms/1", "")
		alex.expect(t, 201, "POST", "/bookings", payload(1, start.Add(time.Hour), ""))
		alex.expect(t, 409, "PUT", path, payload(1, start.Add(time.Minute), ""))
		admin.expect(t, 200, "PUT", path, body)
		admin.expect(t, 200, "DELETE", path, "")
		alex.expect(t, 409, "DELETE", path, "")
		events := alex.expect(t, 200, "GET", "/notifications", "")
		if !bytes.Contains(events, []byte(`"event":"updated"`)) || !bytes.Contains(events, []byte(`"event":"cancelled"`)) {
			t.Fatal("missing update or cancellation")
		}
		search := "/rooms/available?starts_at=" + start.Format(time.RFC3339) + "&ends_at=" + start.Add(time.Hour).Format(time.RFC3339)
		available := alex.expect(t, 200, "GET", search, "")
		if !bytes.Contains(available, []byte("Atlas")) {
			t.Error("cancelled slot still blocked")
		}
		alex.expect(t, 201, "POST", "/bookings", body)
		if bytes.Contains(alex.expect(t, 200, "GET", search, ""), []byte("Atlas")) {
			t.Error("occupied slot available")
		}
	})
	t.Run("series rollback and notifications", func(t *testing.T) {
		next := start.Add(24 * time.Hour)
		alex.expect(t, 201, "POST", "/bookings", payload(2, next, ""))
		before := alex.expect(t, 200, "GET", "/notifications", "")
		series := `,"recurrence":{"frequency":"daily","count":3}`
		alex.expect(t, 409, "POST", "/bookings", payload(2, start, series))
		if !bytes.Equal(before, alex.expect(t, 200, "GET", "/notifications", "")) {
			t.Fatal("partial notifications")
		}
		alex.expect(t, 201, "POST", "/bookings", payload(2, start, ""))
		var items []domain.Booking
		must(t, json.Unmarshal(alex.expect(t, 201, "POST", "/bookings", payload(2, next.Add(24*time.Hour), series)), &items))
		if len(items) != 3 || items[0].SeriesID == nil || items[2].SeriesID == nil || *items[0].SeriesID != *items[2].SeriesID {
			t.Fatal(items)
		}
	})
	t.Run("reminders and automatic release", func(t *testing.T) {
		store, password := setup(t)
		svc := app.Service{Store: store, Key: []byte(rand.Text() + rand.Text()), Grace: 10 * time.Minute, ReminderLead: 15 * time.Minute}
		public := client{router: httpapi.API{Service: svc}.Router()}
		alex := public.login(t, "alex", password.user)
		alex.expect(t, 201, "POST", "/bookings", payload(2, start, ""))
		alex.expect(t, 201, "POST", "/bookings", payload(1, start, ""))
		// Simulate a started meeting without sleeping.
		_, err := store.DB.Exec(ctx, `UPDATE bookings SET starts_at=now()-interval '1 minute' WHERE room_id=1 AND starts_at=$1 AND status='confirmed'`, start)
		must(t, err)
		var id int64
		must(t, store.DB.QueryRow(ctx, "SELECT id FROM bookings WHERE room_id=1 AND starts_at<now() AND status='confirmed'").Scan(&id))
		alex.expect(t, 200, "POST", fmt.Sprintf("/bookings/%d/check-in", id), "")
		for _, at := range []time.Time{start.Add(-time.Minute), start.Add(10 * time.Minute)} {
			for range 2 {
				must(t, store.ProcessDue(ctx, at, svc.Grace, 15*time.Minute))
			}
		}
		var events []domain.Notification
		must(t, json.Unmarshal(alex.expect(t, 200, "GET", "/notifications", ""), &events))
		counts := map[string]int{}
		for _, e := range events {
			counts[e.Event]++
		}
		for _, event := range []string{"released", "reminder", "checked_in"} {
			if counts[event] != 1 {
				t.Errorf("wrong count for %s: %v", event, counts)
			}
		}
		alex.expect(t, 409, "POST", "/bookings", payload(1, start, ""))
		alex.expect(t, 201, "POST", "/bookings", payload(2, start, ""))
	})
}

func TestLegacySeedUpgrade(t *testing.T) {
	store, password := setup(t)
	ctx := t.Context()
	if err := store.Seed(ctx, password.user, password.user); err != domain.ErrInvalid {
		t.Fatal("accepted shared seed password")
	}
	// Recreate the old shared credential while retaining a booking owned by the admin.
	_, err := store.DB.Exec(ctx, `
		UPDATE users SET password_hash=(SELECT password_hash FROM users WHERE email='alex@example.com') WHERE admin;
		INSERT INTO bookings(user_id,room_id,title,starts_at,ends_at)
		SELECT id,1,'existing',now(),now()+interval '1 hour' FROM users WHERE admin`)
	must(t, err)
	must(t, store.Seed(ctx, password.user, password.admin))
	must(t, store.Seed(ctx, password.user, rand.Text()))
	svc := app.Service{Store: store, Key: []byte(rand.Text() + rand.Text())}
	if _, err := svc.Login(ctx, "admin@example.com", password.user); err != domain.ErrUnauthorized {
		t.Fatalf("legacy password still works: %v", err)
	}
	_, err = svc.Login(ctx, "admin@example.com", password.admin)
	must(t, err)
	var count int
	must(t, store.DB.QueryRow(ctx, "SELECT count(*) FROM bookings b JOIN users u ON b.user_id=u.id WHERE u.admin AND b.title='existing'").Scan(&count))
	if count != 1 {
		t.Fatal("lost admin booking during seed upgrade")
	}
}

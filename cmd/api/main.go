package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/vnmchuo/meeting-room-booking/internal/app"
	"github.com/vnmchuo/meeting-room-booking/internal/httpapi"
	"github.com/vnmchuo/meeting-room-booking/internal/postgres"
)

func main() {
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("startup or server failure", "reason", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, os.Interrupt)
	defer stop()
	key := os.Getenv("JWT_SECRET")
	url := os.Getenv("DATABASE_URL")
	if len(key) < 32 || url == "" {
		return errors.New("set DATABASE_URL and JWT_SECRET (at least 32 bytes)")
	}
	seed, err := strconv.ParseBool(os.Getenv("SEED_DEV"))
	if err != nil && os.Getenv("SEED_DEV") != "" {
		return errors.New("invalid SEED_DEV")
	}
	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		return errors.New("invalid database configuration")
	}
	pool, err := postgres.NewPool(ctx, cfg)
	if err != nil {
		return errors.New("invalid database configuration")
	}
	defer pool.Close()
	store := postgres.Store{DB: pool}
	if err := store.Migrate(ctx); err != nil {
		return errors.New("database connection or migration failed")
	}
	if seed {
		if err := store.Seed(ctx, os.Getenv("SEED_PASSWORD"), os.Getenv("SEED_ADMIN_PASSWORD")); err != nil {
			return errors.New("development seed failed, set distinct SEED_PASSWORD and SEED_ADMIN_PASSWORD (12-72 bytes each) and check database access")
		}
	}
	grace, err := duration("GRACE_PERIOD", 10*time.Minute)
	if err != nil {
		return err
	}
	interval, err := duration("WORKER_INTERVAL", 30*time.Second)
	if err != nil {
		return err
	}
	lead, err := duration("REMINDER_LEAD", 15*time.Minute)
	if err != nil {
		return err
	}
	service := app.Service{Store: store, Key: []byte(key), Grace: grace, ReminderLead: lead}
	workerCtx, cancelWorker := context.WithCancel(ctx)
	defer cancelWorker()
	go service.RunWorker(workerCtx, interval)
	api := httpapi.API{Service: service}
	srv := http.Server{Addr: ":8080", Handler: api.Router(), ReadTimeout: 10 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second}
	done := make(chan error, 1)
	go func() { done <- srv.ListenAndServe() }()
	slog.Info("API starting", "address", srv.Addr)
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return srv.Shutdown(shutdown)
	}
}

func duration(name string, fallback time.Duration) (time.Duration, error) {
	raw := os.Getenv(name)
	if raw == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d < time.Second || d > 24*time.Hour {
		return 0, errors.New(name + " must be between 1s and 24h")
	}
	return d, nil
}

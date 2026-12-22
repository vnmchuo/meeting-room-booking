package main

import (
	"context"
	"errors"
	"flag"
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
	web := flag.Bool("web", false, "serve the bundled Roomline demo from /web")
	flag.Parse()
	if err := run(*web); err != nil {
		slog.Error("startup or server failure", "reason", err)
		os.Exit(1)
	}
}

func run(web bool) error {
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, os.Interrupt)
	defer stop()
	addr, err := listenAddress(os.Getenv("PORT"))
	if err != nil {
		return err
	}
	if web {
		if info, err := os.Stat("/web/index.html"); err != nil || !info.Mode().IsRegular() {
			return errors.New("missing Roomline frontend")
		}
	}
	key := os.Getenv("JWT_SECRET")
	url := os.Getenv("DATABASE_URL")
	if len(key) < 32 || url == "" {
		return errors.New("set DATABASE_URL and JWT_SECRET (at least 32 bytes)")
	}
	seed, err := strconv.ParseBool(os.Getenv("SEED_DEV"))
	if err != nil && os.Getenv("SEED_DEV") != "" {
		return errors.New("invalid SEED_DEV")
	}
	if web && seed && (key == os.Getenv("SEED_PASSWORD") || key == os.Getenv("SEED_ADMIN_PASSWORD")) {
		return errors.New("JWT_SECRET must differ from both seed passwords")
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
	var handler http.Handler
	if web {
		handler = api.WebRouter(os.DirFS("/web"))
	} else {
		handler = api.Router()
	}
	srv := http.Server{Addr: addr, Handler: handler, ReadTimeout: 10 * time.Second, WriteTimeout: 20 * time.Second, IdleTimeout: 60 * time.Second}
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

func listenAddress(raw string) (string, error) {
	if raw == "" {
		raw = "8080"
	}
	port, err := strconv.ParseUint(raw, 10, 16)
	if err != nil || port == 0 {
		return "", errors.New("PORT must be between 1 and 65535")
	}
	return "0.0.0.0:" + strconv.FormatUint(port, 10), nil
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

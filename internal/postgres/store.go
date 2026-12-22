package postgres

import (
	"context"
	"embed"
	"errors"
	"io/fs"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"golang.org/x/crypto/bcrypt"

	"github.com/vnmchuo/meeting-room-booking/internal/domain"
)

//go:embed migrations/*.sql
var migrations embed.FS

type Store struct{ DB *pgxpool.Pool }

// NewPool leaves time to roll back and send an error before the HTTP deadline.
func NewPool(ctx context.Context, cfg *pgxpool.Config) (*pgxpool.Pool, error) {
	cfg.ConnConfig.RuntimeParams["lock_timeout"] = "4s"
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = "8s"
	return pgxpool.NewWithConfig(ctx, cfg)
}

func (s Store) Migrate(ctx context.Context) error {
	db := stdlib.OpenDBFromPool(s.DB)
	defer db.Close()
	files, err := fs.Sub(migrations, "migrations")
	if err != nil {
		return err
	}
	// A provider keeps migration configuration local to this database.
	provider, err := goose.NewProvider(goose.DialectPostgres, db, files)
	if err != nil {
		return err
	}
	_, err = provider.Up(ctx)
	return err
}

func (s Store) Seed(ctx context.Context, password string) error {
	if len(password) < 12 || len(password) > 72 {
		return domain.ErrInvalid
	}
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		for _, email := range []string{"admin@example.com", "alex@example.com", "sam@example.com"} {
			hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
			if err != nil {
				return err
			}
			if _, err = tx.Exec(ctx, "INSERT INTO users(email,password_hash,admin) VALUES($1,$2,$3) ON CONFLICT DO NOTHING", email, string(hash), email == "admin@example.com"); err != nil {
				return err
			}
		}
		_, err := tx.Exec(ctx, "INSERT INTO rooms(name,capacity) SELECT * FROM (VALUES ('Atlas',4),('Orion',10)) AS demo(name,capacity) WHERE NOT EXISTS (SELECT FROM rooms) ON CONFLICT DO NOTHING")
		return err
	})
}

func (s Store) Credentials(ctx context.Context, email string) (domain.User, string, error) {
	var u domain.User
	var hash string
	err := s.DB.QueryRow(ctx, "SELECT id,email,admin,password_hash FROM users WHERE email=$1", email).Scan(&u.ID, &u.Email, &u.Admin, &hash)
	if errors.Is(err, pgx.ErrNoRows) {
		err = domain.ErrUnauthorized
	}
	return u, hash, err
}

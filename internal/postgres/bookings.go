package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/vnmchuo/meeting-room-booking/internal/domain"
)

const columns = "id,user_id,room_id,title,starts_at,ends_at,status,series_id,revision"

func scanBooking(row pgx.Row) (domain.Booking, error) {
	var b domain.Booking
	err := row.Scan(&b.ID, &b.UserID, &b.RoomID, &b.Title, &b.Start, &b.End, &b.Status, &b.SeriesID, &b.Revision)
	return b, translate(err)
}

func lockRoom(ctx context.Context, tx pgx.Tx, id int64) error {
	var active bool
	return translate(tx.QueryRow(ctx, "SELECT active FROM rooms WHERE id=$1 AND active FOR SHARE", id).Scan(&active))
}

func (s Store) Create(ctx context.Context, owner int64, items []domain.Details, lead time.Duration) ([]domain.Booking, error) {
	var result []domain.Booking
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if err := lockRoom(ctx, tx, items[0].RoomID); err != nil {
			return err
		}
		// Occurrences are chronological. The first start bounds the entire series.
		if !items[0].Start.After(time.Now()) {
			return domain.ErrInvalid
		}
		var series *string
		if len(items) > 1 {
			if err := tx.QueryRow(ctx, "SELECT gen_random_uuid()::text").Scan(&series); err != nil {
				return err
			}
		}
		for _, d := range items {
			b, err := scanBooking(tx.QueryRow(ctx, `INSERT INTO bookings(user_id,room_id,title,starts_at,ends_at,series_id)
 VALUES($1,$2,$3,$4,$5,$6) RETURNING `+columns, owner, d.RoomID, d.Title, d.Start, d.End, series))
			if err != nil {
				return err
			}
			if err := notify(ctx, tx, b, "created", lead); err != nil {
				return err
			}
			result = append(result, b)
		}
		// Exclusion checks and event inserts can also wait on other transactions.
		if !items[0].Start.After(time.Now()) {
			return domain.ErrInvalid
		}
		return ctx.Err()
	})
	return result, translate(err)
}

// Change calls apply on copies of the locked row. It must only mutate its argument.
// Replay the same transition with the current clock after any persistence waits.
func (s Store) Change(ctx context.Context, id int64, lead time.Duration, apply func(*domain.Booking) error) (domain.Booking, error) {
	var result domain.Booking
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		b, err := scanBooking(tx.QueryRow(ctx, "SELECT "+columns+" FROM bookings WHERE id=$1 FOR UPDATE", id))
		if err != nil {
			return err
		}
		original := b
		if err := apply(&b); err != nil {
			return err
		}
		if b.Status == "confirmed" {
			if err := lockRoom(ctx, tx, b.RoomID); err != nil {
				return err
			}
		}
		result, err = scanBooking(tx.QueryRow(ctx, `UPDATE bookings SET room_id=$2,title=$3,starts_at=$4,ends_at=$5,status=$6,
 revision=revision+1 WHERE id=$1 RETURNING `+columns, id, b.RoomID, b.Title, b.Start, b.End, b.Status))
		if err != nil {
			return err
		}
		event := result.Status
		if event == "confirmed" {
			event = "updated"
		}
		if err := notify(ctx, tx, result, event, lead); err != nil {
			return err
		}
		// Recheck both the original lifecycle and the replacement time before commit.
		if err := apply(&original); err != nil {
			return err
		}
		return ctx.Err()
	})
	return result, translate(err)
}

func (s Store) History(ctx context.Context, u domain.User, p domain.Page) ([]domain.Booking, error) {
	rows, err := s.DB.Query(ctx, "SELECT "+columns+" FROM bookings WHERE user_id=$1 OR $2 ORDER BY starts_at DESC,id DESC LIMIT $3 OFFSET $4", u.ID, u.Admin, p.Limit, p.Offset)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (domain.Booking, error) { return scanBooking(row) })
}

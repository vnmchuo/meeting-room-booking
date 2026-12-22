package postgres

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/vnmchuo/meeting-room-booking/internal/domain"
)

func translate(err error) error {
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.ErrNotFound
	}
	var e *pgconn.PgError
	if errors.As(err, &e) {
		switch e.Code {
		case "23P01", "23505", "40P01":
			return domain.ErrConflict
		case "22021", "22003":
			return domain.ErrInvalid
		}
	}
	return err
}

func (s Store) Rooms(ctx context.Context, w *domain.Window, minCapacity int, page domain.Page) ([]domain.Room, error) {
	query := "SELECT id,name,capacity,active FROM rooms r WHERE active AND capacity >= $1"
	args := []any{minCapacity, page.Limit, page.Offset}
	if w != nil {
		query += ` AND NOT EXISTS (SELECT FROM bookings WHERE room_id=r.id AND status IN ('confirmed','checked_in')
 AND tstzrange(starts_at,ends_at,'[)') && tstzrange($4,$5,'[)'))`
		args = append(args, w.Start, w.End)
	}
	rows, err := s.DB.Query(ctx, query+" ORDER BY id LIMIT $2 OFFSET $3", args...)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[domain.Room])
}

func (s Store) SaveRoom(ctx context.Context, id int64, in domain.RoomInput) (domain.Room, error) {
	var room domain.Room
	if err := in.Validate(); err != nil {
		return room, err
	}
	room.RoomInput = in
	query := "INSERT INTO rooms(name,capacity) VALUES ($1,$2)"
	args := []any{in.Name, in.Capacity}
	if id != 0 {
		query = "UPDATE rooms SET name=$1,capacity=$2 WHERE id=$3 AND active"
		args = append(args, id)
	}
	// Keep the statement uncommitted until the caller's deadline is checked.
	err := pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, query+" RETURNING id,active", args...).Scan(&room.ID, &room.Active); err != nil {
			return err
		}
		return ctx.Err()
	})
	return room, translate(err)
}

func (s Store) Retire(ctx context.Context, id int64) error {
	return pgx.BeginFunc(ctx, s.DB, func(tx pgx.Tx) error {
		// Separate statements give the second query a fresh snapshot after waiting on creators.
		var busy bool
		if err := tx.QueryRow(ctx, "SELECT active FROM rooms WHERE id=$1 AND active FOR UPDATE", id).Scan(&busy); err != nil {
			return translate(err)
		}
		err := tx.QueryRow(ctx, `SELECT EXISTS(SELECT FROM bookings WHERE room_id=$1 AND status IN ('confirmed','checked_in') AND ends_at>clock_timestamp())`, id).Scan(&busy)
		if err != nil {
			return err
		}
		if busy {
			return domain.ErrConflict
		}
		if _, err = tx.Exec(ctx, "UPDATE rooms SET active=false WHERE id=$1", id); err != nil {
			return translate(err)
		}
		return ctx.Err()
	})
}

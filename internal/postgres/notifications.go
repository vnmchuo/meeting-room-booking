package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/vnmchuo/meeting-room-booking/internal/domain"
)

func notify(ctx context.Context, tx pgx.Tx, b domain.Booking, event string, lead time.Duration) error {
	insert := func(event string) error {
		_, err := tx.Exec(ctx, `INSERT INTO notifications(booking_id,user_id,event,revision,starts_at) VALUES($1,$2,$3,$4,$5)`, b.ID, b.UserID, event, b.Revision, b.Start)
		return err
	}
	if err := insert(event); err != nil {
		return err
	}
	// A booking can start before the next poll. The worker's ON CONFLICT
	// shares the same (booking, revision, event) key with this transaction.
	if b.Status == "confirmed" && !b.Start.After(time.Now().Add(lead)) {
		return insert("reminder")
	}
	return nil
}

func (s Store) Inbox(ctx context.Context, uid int64, p domain.Page) ([]domain.Notification, error) {
	rows, err := s.DB.Query(ctx, `SELECT id,booking_id,event,revision,starts_at,created_at FROM notifications
 WHERE user_id=$1 ORDER BY id DESC LIMIT $2 OFFSET $3`, uid, p.Limit, p.Offset)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[domain.Notification])
}

// ProcessDue uses one atomic SQL statement per job. Concurrent workers skip locked rows.
func (s Store) ProcessDue(ctx context.Context, now time.Time, grace, lead time.Duration) error {
	_, err := s.DB.Exec(ctx, `
 WITH due AS (
    SELECT id FROM bookings WHERE status='confirmed' AND starts_at <= $1
      AND (starts_at <= $2 OR ends_at <= $1)
    ORDER BY starts_at,id FOR UPDATE SKIP LOCKED
 ), released AS (
    UPDATE bookings b SET status='released',revision=revision+1
    FROM due WHERE b.id=due.id RETURNING b.*
 )
 INSERT INTO notifications(booking_id,user_id,event,revision,starts_at)
 SELECT id,user_id,'released',revision,starts_at FROM released`, now, now.Add(-grace))
	if err != nil {
		return err
	}
	_, err = s.DB.Exec(ctx, `
 WITH due AS (
    SELECT * FROM bookings WHERE status='confirmed' AND starts_at > $1 AND starts_at <= $2
    ORDER BY starts_at,id FOR UPDATE SKIP LOCKED
 )
 INSERT INTO notifications(booking_id,user_id,event,revision,starts_at)
 SELECT id,user_id,'reminder',revision,starts_at FROM due
 ON CONFLICT (booking_id,revision,event) DO NOTHING`, now, now.Add(lead))
	return err
}

package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/vnmchuo/meeting-room-booking/internal/domain"
)

type RoomUsage struct {
	RoomID      int64   `json:"room_id"`
	Name        string  `json:"name"`
	Utilization float64 `json:"utilization_percent"`
	NoShows     int64   `json:"no_shows"`
}

// Usage clips attended reservations to the report window. No-shows count by start time.
func (s Store) Usage(ctx context.Context, from, to time.Time, p domain.Page) ([]RoomUsage, error) {
	rows, err := s.DB.Query(ctx, `
 SELECT r.id, r.name,
        round(100 * coalesce(sum(extract(epoch FROM
           least(b.ends_at,$2) - greatest(b.starts_at,$1)))
           FILTER (WHERE b.status='checked_in'),0)
           / extract(epoch FROM ($2::timestamptz - $1::timestamptz)),2)::float8,
        count(*) FILTER (WHERE b.status='released' AND b.starts_at >= $1)
 FROM rooms r
 LEFT JOIN bookings b ON b.room_id=r.id AND b.starts_at < $2 AND b.ends_at > $1
     AND b.status IN ('checked_in','released')
 GROUP BY r.id ORDER BY r.id LIMIT $3 OFFSET $4`, from, to, p.Limit, p.Offset)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[RoomUsage])
}

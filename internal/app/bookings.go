package app

import (
	"context"
	"time"

	"github.com/vnmchuo/meeting-room-booking/internal/domain"
)

func (s Service) Create(ctx context.Context, u domain.User, req domain.CreateRequest) ([]domain.Booking, error) {
	items, err := req.Occurrences(time.Now())
	if err != nil {
		return nil, err
	}
	return s.Store.Create(ctx, u.ID, items, s.ReminderLead)
}

func (s Service) Edit(ctx context.Context, u domain.User, id int64, d *domain.Details) (domain.Booking, error) {
	return s.Store.Change(ctx, id, s.ReminderLead, func(b *domain.Booking) error {
		now := time.Now()
		if err := b.CanEdit(u, now); err != nil {
			return err
		}
		if d == nil {
			b.Status = "cancelled"
			return nil
		}
		replacement := *d
		if err := replacement.Validate(now); err != nil {
			return err
		}
		b.Details = replacement
		return nil
	})
}

func (s Service) CheckIn(ctx context.Context, u domain.User, id int64) (domain.Booking, error) {
	return s.Store.Change(ctx, id, s.ReminderLead, func(b *domain.Booking) error {
		return b.CheckIn(u, time.Now(), s.Grace)
	})
}

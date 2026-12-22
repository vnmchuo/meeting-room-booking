package app

import (
	"context"
	"log/slog"
	"time"
)

func (s Service) RunWorker(ctx context.Context, interval, lead time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		if err := s.Store.ProcessDue(ctx, time.Now(), s.Grace, lead); err != nil && ctx.Err() == nil {
			slog.Error("booking maintenance failed, retrying on next tick")
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

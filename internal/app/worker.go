package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"
)

func (s Service) RunWorker(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		job, cancel := context.WithTimeout(ctx, 12*time.Second)
		err := s.Store.ProcessDue(job, time.Now(), s.Grace, s.ReminderLead)
		cancel()
		if err != nil && ctx.Err() == nil {
			var dbErr interface{ SQLState() string }
			var state string
			if errors.As(err, &dbErr) {
				state = dbErr.SQLState()
			}
			slog.Error("booking maintenance failed, retrying on next tick", "type", fmt.Sprintf("%T", err), "sqlstate", state)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

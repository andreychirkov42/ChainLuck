package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/andreychirkov42/ChainLuck/backend/internal/rounds"
)

const eventPollInterval = 2 * time.Second

func watchEvents(ctx context.Context, attempt func(context.Context) error, interval time.Duration) error {
	for {
		if ctx.Err() != nil {
			return nil
		}
		request, cancel := context.WithTimeout(ctx, rpcTimeout)
		err := attempt(request)
		cancel()
		if ctx.Err() != nil {
			return nil
		}
		if err != nil && !errors.Is(err, casino.ErrEventRequest) && !errors.Is(err, casino.ErrReadRequest) &&
			!errors.Is(err, rounds.ErrQueueChanged) && !errors.Is(err, context.DeadlineExceeded) {
			return err
		}
		if err != nil {
			slog.Warn("проход не завершён, запрос будет повторён", "err", err)
		}
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil
		case <-timer.C:
		}
	}
}
func eventRequestError(ctx context.Context, operation string) error {
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return fmt.Errorf("%s: %w", operation, casino.ErrEventRequest)
}

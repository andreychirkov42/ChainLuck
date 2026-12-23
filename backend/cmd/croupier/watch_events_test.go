package main

import (
	"context"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/ethereum/go-ethereum/core/types"
)

func TestWatchEventsRetriesRPCWithoutAdvancingPosition(t *testing.T) {
	store := scanStore(t, filepath.Join(t.TempDir(), "events.db"))
	node := &scanNode{head: 4, failLogs: true}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	calls := 0
	attempt := func(ctx context.Context) error {
		calls++
		if calls == 2 {
			if _, err := store.EventCursor(ctx); !errors.Is(err, sql.ErrNoRows) {
				t.Fatalf("position advanced: %v", err)
			}
			node.failLogs = false
			bet := betRPCLog()
			bet.BlockHash = scanHeader(3).Hash()
			node.logs = []types.Log{bet}
		}
		err := syncEvents(ctx, node, store, betRPCLog().Address)
		if calls == 2 {
			if err != nil {
				t.Error(err)
			}
			cancel()
		}
		return err
	}
	if err := watchEvents(ctx, attempt, time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if calls != 2 || len(node.ranges) != 2 || node.ranges[0] != node.ranges[1] {
		t.Fatalf("calls=%d ranges=%v", calls, node.ranges)
	}
	events, err := store.Events(t.Context(), 0, 4)
	if err != nil || len(events) != 1 {
		t.Fatalf("events=%v err=%v", events, err)
	}
}

func TestWatchEventsStopsOnPermanentError(t *testing.T) {
	want := errors.New("changed chain")
	calls := 0
	err := watchEvents(t.Context(), func(context.Context) error { calls++; return want }, time.Millisecond)
	if !errors.Is(err, want) || calls != 1 {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
}

func TestWatchEventsStopsDuringWait(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	called := make(chan struct{})
	go func() {
		done <- watchEvents(ctx, func(context.Context) error { close(called); return nil }, time.Hour)
	}()
	<-called
	cancel()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("cancellation did not interrupt wait")
	}
}

func TestWatchEventsStopsRequestOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	calls := 0
	err := watchEvents(ctx, func(ctx context.Context) error {
		calls++
		if _, ok := ctx.Deadline(); !ok {
			t.Error("request has no deadline")
		}
		cancel()
		<-ctx.Done()
		return ctx.Err()
	}, time.Millisecond)
	if err != nil || calls != 1 {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
}

func TestWatchEventsRetriesRequestTimeout(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	calls := 0
	err := watchEvents(ctx, func(context.Context) error {
		calls++
		if calls == 1 {
			return context.DeadlineExceeded
		}
		cancel()
		return casino.ErrEventRequest
	}, time.Millisecond)
	if err != nil || calls != 2 {
		t.Fatalf("calls=%d err=%v", calls, err)
	}
}

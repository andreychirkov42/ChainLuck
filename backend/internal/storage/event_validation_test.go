package storage

import (
	"context"
	"path/filepath"
	"sync"
	"testing"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/ethereum/go-ethereum/common"
)

func TestEventBatchRejectsInvalidSourcePositionOrData(t *testing.T) {
	cases := []struct {
		name   string
		change func(*EventBatch)
	}{
		{"network", func(b *EventBatch) { b.Genesis = common.HexToHash("0xaa") }},
		{"contract", func(b *EventBatch) { b.Address = common.HexToAddress("0xbb") }},
		{"gap", func(b *EventBatch) { b.From = 4 }},
		{"anchor", func(b *EventBatch) { b.PreviousBlockHash = common.Hash{} }},
		{"backwards", func(b *EventBatch) { b.To = 1 }},
		{"too many blocks", func(b *EventBatch) { b.To = b.From + 1000 }},
		{"overflow", func(b *EventBatch) { b.To = ^uint64(0) }},
		{"missing result", func(b *EventBatch) { b.Events = nil }},
		{"empty block hash", func(b *EventBatch) { b.BlockHash = common.Hash{} }},
		{"unknown event", func(b *EventBatch) { b.Events[0].Name = "Unknown" }},
		{"missing round", func(b *EventBatch) { b.Events[0].RoundID = nil }},
		{"outside range", func(b *EventBatch) { b.Events[0].BlockNumber = 10 }},
		{"wrong end hash", func(b *EventBatch) { b.Events[0].BlockHash = common.HexToHash("0xee") }},
		{"duplicate", func(b *EventBatch) { b.Events = append(b.Events, b.Events[0]) }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := openTestStore(t, filepath.Join(t.TempDir(), "events.db"))
			first := eventBatch()
			if err := store.SaveEventBatch(t.Context(), first); err != nil {
				t.Fatal(err)
			}
			batch := EventBatch{Genesis: first.Genesis, Address: first.Address, From: 3, To: 3,
				PreviousBlockHash: first.BlockHash, BlockHash: common.HexToHash("0xc3"), Events: first.Events}
			batch.Events[0].BlockNumber, batch.Events[0].BlockHash = 3, batch.BlockHash
			tc.change(&batch)
			if err := store.SaveEventBatch(t.Context(), batch); err == nil {
				t.Fatal("accepted invalid batch")
			}
			assertEventPosition(t, store, false)
		})
	}
}

func TestFailedCursorWriteRollsBackInsertedEvents(t *testing.T) {
	for _, isFirst := range []bool{true, false} {
		t.Run(map[bool]string{true: "first", false: "next"}[isFirst], func(t *testing.T) {
			store := openTestStore(t, filepath.Join(t.TempDir(), "events.db"))
			batch := eventBatch()
			operation := "INSERT"
			if !isFirst {
				if err := store.SaveEventBatch(t.Context(), batch); err != nil {
					t.Fatal(err)
				}
				batch.From, batch.To, batch.PreviousBlockHash = 3, 4, batch.BlockHash
				batch.Events[0].BlockNumber = 3
				operation = "UPDATE"
			}
			if _, err := store.db.Exec("CREATE TRIGGER reject_cursor BEFORE " + operation + ` ON event_scan
				BEGIN SELECT RAISE(ABORT, 'test cursor failure'); END`); err != nil {
				t.Fatal(err)
			}
			if err := store.SaveEventBatch(t.Context(), batch); err == nil {
				t.Fatal("ignored cursor failure")
			}
			assertEventPosition(t, store, isFirst)
		})
	}
}

func TestConcurrentEventBatchesAdvanceCursorOnlyOnce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.db")
	first, second := openTestStore(t, path), openTestStore(t, path)
	batch := eventBatch()
	batch.Events = []casino.Event{}
	start := make(chan struct{})
	results := make(chan error, 2)
	var workers sync.WaitGroup
	for _, store := range []*Store{first, second} {
		workers.Go(func() { <-start; results <- store.SaveEventBatch(t.Context(), batch) })
	}
	close(start)
	workers.Wait()
	close(results)
	count := 0
	for err := range results {
		if err == nil {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("successful writers=%d, want 1", count)
	}
}

func TestEventOperationsHonorCancellationAndRejectBrokenPayload(t *testing.T) {
	store := openTestStore(t, filepath.Join(t.TempDir(), "events.db"))
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := store.SaveEventBatch(ctx, eventBatch()); err == nil {
		t.Fatal("ignored cancellation")
	}
	if _, err := store.EventCursor(ctx); err == nil {
		t.Fatal("ignored cursor cancellation")
	}
	if _, err := store.Events(ctx, 0, 2); err == nil {
		t.Fatal("ignored read cancellation")
	}
	if err := store.SaveEventBatch(t.Context(), eventBatch()); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec("UPDATE casino_events SET payload = ?", "{}"); err != nil {
		t.Fatal(err)
	}
	if events, err := store.Events(t.Context(), 0, 2); err == nil || events != nil {
		t.Fatalf("accepted broken payload: %v, %v", events, err)
	}
}

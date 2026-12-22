package storage

import (
	"math/big"
	"path/filepath"
	"testing"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/ethereum/go-ethereum/common"
)

func TestEventBatchRejectsBrokenGenesisAndFirstPosition(t *testing.T) {
	for _, change := range []func(*EventBatch){
		func(b *EventBatch) { b.Genesis = common.Hash{} },
		func(b *EventBatch) { b.Address = common.Address{} },
		func(b *EventBatch) { b.From = 1 },
		func(b *EventBatch) { b.PreviousBlockHash = b.Genesis },
		func(b *EventBatch) { b.To = 0; b.Events = []casino.Event{} },
		func(b *EventBatch) { b.Events[0].BlockNumber = 0 },
		func(b *EventBatch) { b.Events[0].Commitment = common.Hash{} },
		func(b *EventBatch) { b.Events[0].RoundID = new(big.Int).Lsh(big.NewInt(1), 256) },
	} {
		store := openTestStore(t, filepath.Join(t.TempDir(), "events.db"))
		batch := eventBatch()
		change(&batch)
		if err := store.SaveEventBatch(t.Context(), batch); err == nil {
			t.Fatal("accepted invalid first batch")
		}
		assertEventPosition(t, store, true)
	}
}

func TestEventCursorRejectsDamagedIdentity(t *testing.T) {
	store := openTestStore(t, filepath.Join(t.TempDir(), "events.db"))
	batch := eventBatch()
	batch.To, batch.BlockHash, batch.Events = 0, batch.Genesis, []casino.Event{}
	if err := store.SaveEventBatch(t.Context(), batch); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec("UPDATE event_scan SET genesis = ?", common.Hash{}.Bytes()); err != nil {
		t.Fatal(err)
	}
	if _, err := store.EventCursor(t.Context()); err == nil {
		t.Fatal("accepted damaged cursor")
	}
}

func TestStoredEventReadRejectsMismatchedMetadataAndInvalidRanges(t *testing.T) {
	store := openTestStore(t, filepath.Join(t.TempDir(), "events.db"))
	if err := store.SaveEventBatch(t.Context(), eventBatch()); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec("UPDATE casino_events SET log_index = 1"); err != nil {
		t.Fatal(err)
	}
	if got, err := store.Events(t.Context(), 0, 2); err == nil || got != nil {
		t.Fatalf("accepted changed metadata: %v, %v", got, err)
	}
	for _, bounds := range [][2]uint64{{2, 1}, {0, 1000}, {0, ^uint64(0)}} {
		if _, err := store.Events(t.Context(), bounds[0], bounds[1]); err == nil {
			t.Fatal("accepted invalid read range")
		}
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Events(t.Context(), 0, 2); err == nil {
		t.Fatal("accepted read after close")
	}
}

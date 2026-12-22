package storage

import (
	"database/sql"
	"errors"
	"math/big"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/andreychirkov42/ChainLuck/backend/internal/secrets"
	"github.com/ethereum/go-ethereum/common"
)

func eventBatch() EventBatch {
	return EventBatch{
		Genesis: common.HexToHash("0xa1"), Address: common.HexToAddress("0xb1"), From: 0, To: 2,
		BlockHash: common.HexToHash("0xc2"),
		Events: []casino.Event{{Name: "RoundOpened", RoundID: big.NewInt(1), Commitment: common.HexToHash("0xd1"),
			BlockNumber: 1, BlockHash: common.HexToHash("0xc1"), TxHash: common.HexToHash("0xe1")}},
	}
}

func TestEventBatchSurvivesReopeningDatabase(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.db")
	store, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.EventCursor(t.Context()); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("initial cursor error=%v", err)
	}
	batch := eventBatch()
	if err := store.SaveEventBatch(t.Context(), batch); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store = openTestStore(t, path)
	cursor, err := store.EventCursor(t.Context())
	if err != nil || cursor.Genesis != batch.Genesis || cursor.Address != batch.Address || cursor.BlockNumber != batch.To || cursor.BlockHash != batch.BlockHash {
		t.Fatalf("unexpected cursor: %+v, %v", cursor, err)
	}
	got, err := store.Events(t.Context(), 0, 2)
	if err != nil || !reflect.DeepEqual(got, batch.Events) {
		t.Fatalf("events=%+v, error=%v", got, err)
	}
}

func TestEmptyEventBatchAdvancesCursorWithoutChangingEvents(t *testing.T) {
	store := openTestStore(t, filepath.Join(t.TempDir(), "events.db"))
	batch := eventBatch()
	if err := store.SaveEventBatch(t.Context(), batch); err != nil {
		t.Fatal(err)
	}
	next := EventBatch{Genesis: batch.Genesis, Address: batch.Address, From: 3, To: 5,
		PreviousBlockHash: batch.BlockHash, BlockHash: common.HexToHash("0xc5"), Events: []casino.Event{}}
	if err := store.SaveEventBatch(t.Context(), next); err != nil {
		t.Fatal(err)
	}
	cursor, err := store.EventCursor(t.Context())
	if err != nil || cursor.BlockNumber != 5 || cursor.BlockHash != next.BlockHash {
		t.Fatalf("cursor=%+v, error=%v", cursor, err)
	}
	got, err := store.Events(t.Context(), 3, 5)
	if err != nil || len(got) != 0 {
		t.Fatalf("empty range=%v, error=%v", got, err)
	}
	if err := store.SaveEventBatch(t.Context(), batch); err == nil {
		t.Fatal("accepted stale batch")
	}
	got, err = store.Events(t.Context(), 0, 5)
	if err != nil || !reflect.DeepEqual(got, batch.Events) {
		t.Fatal("retry changed events")
	}
}

func TestFailedEventInsertRollsBackEventsAndCursor(t *testing.T) {
	for _, isFirst := range []bool{true, false} {
		t.Run(map[bool]string{true: "first", false: "next"}[isFirst], func(t *testing.T) {
			store := openTestStore(t, filepath.Join(t.TempDir(), "events.db"))
			batch := eventBatch()
			if !isFirst {
				if err := store.SaveEventBatch(t.Context(), batch); err != nil {
					t.Fatal(err)
				}
				batch.From, batch.To, batch.PreviousBlockHash = 3, 4, batch.BlockHash
			}
			batch.Events = []casino.Event{batch.Events[0], batch.Events[0]}
			batch.Events[0].BlockNumber, batch.Events[1].BlockNumber = max(batch.From, 1), max(batch.From, 1)
			batch.Events[1].LogIndex = 1
			if _, err := store.db.Exec(`CREATE TRIGGER reject_second BEFORE INSERT ON casino_events
				WHEN NEW.log_index = 1 BEGIN SELECT RAISE(ABORT, 'test insert failure'); END`); err != nil {
				t.Fatal(err)
			}
			if err := store.SaveEventBatch(t.Context(), batch); err == nil {
				t.Fatal("accepted failed insert")
			}
			assertEventPosition(t, store, isFirst)
		})
	}
}

func assertEventPosition(t *testing.T, store *Store, isFirst bool) {
	t.Helper()
	cursor, err := store.EventCursor(t.Context())
	if isFirst && !errors.Is(err, sql.ErrNoRows) || !isFirst && (err != nil || cursor.BlockNumber != 2) {
		t.Fatalf("cursor moved after failure: %+v, %v", cursor, err)
	}
	var count int
	if err := store.db.QueryRow("SELECT count(*) FROM casino_events").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if isFirst && count != 0 || !isFirst && count != 1 {
		t.Fatalf("partial batch saved: %d rows", count)
	}
}

func TestEventBatchPreservesUint256Values(t *testing.T) {
	store := openTestStore(t, filepath.Join(t.TempDir(), "events.db"))
	batch := eventBatch()
	large := new(big.Int).Lsh(big.NewInt(1), 200)
	batch.Events = []casino.Event{{Name: "BetPlaced", RoundID: large, Amount: large, Deadline: large,
		Player: common.HexToAddress("0xf1"), BlockNumber: 2, BlockHash: batch.BlockHash,
		TxHash: common.HexToHash("0xe2"), LogIndex: 1}}
	if err := store.SaveEventBatch(t.Context(), batch); err != nil {
		t.Fatal(err)
	}
	got, err := store.Events(t.Context(), 2, 2)
	if err != nil || !reflect.DeepEqual(got, batch.Events) {
		t.Fatalf("uint256 changed: %+v, %v", got, err)
	}
}

func TestExistingDatabaseKeepsSecretsWhenEventTablesAreAdded(t *testing.T) {
	path := filepath.Join(t.TempDir(), "existing.db")
	store, err := Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	secret := secrets.Secret{1, 2, 3}
	if err := store.SaveSecret(t.Context(), secret); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveOpenRoundTransaction(t.Context(), secret.Hash(), 7, common.HexToHash("0xa1"), []byte{1, 2}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.db.Exec("DROP TABLE casino_events; DROP TABLE event_scan;"); err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	store = openTestStore(t, path)
	if got, err := store.Secret(t.Context(), secret.Hash()); err != nil || got != secret {
		t.Fatalf("secret changed: %v", err)
	}
	if got, err := store.OpenRoundTransaction(t.Context(), secret.Hash()); err != nil || got.Nonce != 7 {
		t.Fatalf("transaction changed: %v", err)
	}
	if err := store.SaveEventBatch(t.Context(), eventBatch()); err != nil {
		t.Fatal(err)
	}
}

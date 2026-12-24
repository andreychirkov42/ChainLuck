package storage

import (
	"math/big"
	"path/filepath"
	"testing"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/ethereum/go-ethereum/common"
)

func historyFixture(t *testing.T) *Store {
	t.Helper()
	store := openTestStore(t, filepath.Join(t.TempDir(), "history.db"))
	batch := eventBatch()
	batch.Events = []casino.Event{}
	for i := range 5 {
		player := common.Address{1}
		if i == 1 {
			player = common.Address{2}
		}
		batch.Events = append(batch.Events, casino.Event{Name: "BetPlaced", RoundID: big.NewInt(int64(i) + 1), Player: player,
			Amount: new(big.Int).Lsh(big.NewInt(1), 200), Deadline: big.NewInt(301), BlockNumber: 2, BlockHash: batch.BlockHash, TxHash: common.Hash{byte(i) + 1}, LogIndex: uint(i)})
	}
	if err := store.SaveEventBatch(t.Context(), batch); err != nil {
		t.Fatal(err)
	}
	return store
}

func TestBetHistoryFiltersAndPaginatesNewestFirst(t *testing.T) {
	store := historyFixture(t)
	query := BetQuery{Player: common.Address{1}, Limit: 2, Through: 2}
	page, err := store.BetHistory(t.Context(), query)
	if err != nil || len(page.Bets) != 2 || !page.HasMore || page.Bets[0].RoundID.Int64() != 5 || page.Bets[1].RoundID.Int64() != 4 {
		t.Fatalf("page=%v err=%v", page, err)
	}
	query.Offset = 2
	page, err = store.BetHistory(t.Context(), query)
	if err != nil || len(page.Bets) != 2 || page.HasMore || page.Bets[0].RoundID.Int64() != 3 || page.Bets[1].RoundID.Int64() != 1 {
		t.Fatalf("page=%v err=%v", page, err)
	}
	query.Player = common.Address{3}
	page, err = store.BetHistory(t.Context(), query)
	if err != nil || page.Bets == nil || len(page.Bets) != 0 || page.HasMore {
		t.Fatalf("page=%v err=%v", page, err)
	}
}

func TestBetHistoryKeepsSnapshotWhenNewBlocksArrive(t *testing.T) {
	store := historyFixture(t)
	cursor, err := store.EventCursor(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	event := casino.Event{Name: "BetPlaced", RoundID: big.NewInt(6), Player: common.Address{1}, Amount: big.NewInt(7),
		Deadline: big.NewInt(301), BlockNumber: 3, BlockHash: common.Hash{3}, TxHash: common.Hash{6}}
	batch := EventBatch{Genesis: cursor.Genesis, Address: cursor.Address, From: 3, To: 3, PreviousBlockHash: cursor.BlockHash, BlockHash: event.BlockHash, Events: []casino.Event{event}}
	if err := store.SaveEventBatch(t.Context(), batch); err != nil {
		t.Fatal(err)
	}
	for _, through := range []uint64{2, 3} {
		page, err := store.BetHistory(t.Context(), BetQuery{Player: common.Address{1}, Limit: 10, Through: through})
		want := int64(5)
		if through == 3 {
			want = 6
		}
		if err != nil || page.Bets[0].RoundID.Int64() != want {
			t.Fatalf("page=%v err=%v", page, err)
		}
	}
}

func TestBetHistoryRejectsInvalidQueryAndCorruptRows(t *testing.T) {
	store := historyFixture(t)
	for _, query := range []BetQuery{
		{Player: common.Address{}, Limit: 1, Through: 2}, {Player: common.Address{1}, Limit: 0, Through: 2},
		{Player: common.Address{1}, Limit: 101, Through: 2}, {Player: common.Address{1}, Limit: 1, Offset: -1, Through: 2},
		{Player: common.Address{1}, Limit: 1, Through: 3},
	} {
		if _, err := store.BetHistory(t.Context(), query); err == nil {
			t.Fatal("accepted invalid query")
		}
	}
	if _, err := store.db.Exec("UPDATE casino_events SET payload = json_set(payload,'$.Amount',0) WHERE log_index=4"); err != nil {
		t.Fatal(err)
	}
	page, err := store.BetHistory(t.Context(), BetQuery{Player: common.Address{1}, Limit: 10, Through: 2})
	if err == nil || page.Bets != nil {
		t.Fatalf("partial page=%v err=%v", page, err)
	}
}

func TestBetHistoryReportsPaginationBoundary(t *testing.T) {
	store := historyFixture(t)
	_, err := store.db.Exec(`WITH RECURSIVE positions(n) AS (SELECT 5 UNION ALL SELECT n+1 FROM positions WHERE n < ?)
  INSERT INTO casino_events(block_number,log_index,payload)
  SELECT 2,n,json_set((SELECT payload FROM casino_events WHERE log_index=4),'$.LogIndex',n,'$.RoundID',n+1)
  FROM positions`, MaxBetOffset+2)
	if err != nil {
		t.Fatal(err)
	}
	page, err := store.BetHistory(t.Context(), BetQuery{Player: common.Address{1}, Limit: 1, Offset: MaxBetOffset, Through: 2})
	if err != nil || len(page.Bets) != 1 || page.HasMore || !page.Truncated {
		t.Fatalf("page=%v err=%v", page, err)
	}
}

package storage

import (
	"math/big"
	"path/filepath"
	"testing"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

func completedHistory(t *testing.T) (*Store, common.Address) {
	t.Helper()
	store := openTestStore(t, filepath.Join(t.TempDir(), "outcomes.db"))
	player := common.Address{1}
	secret := common.Hash{7}
	batch := eventBatch()
	batch.To = 3
	batch.BlockHash = common.Hash{3}
	items := []casino.Event{
		{Name: "RoundOpened", RoundID: big.NewInt(1), Commitment: crypto.Keccak256Hash(secret[:])},
		{Name: "BetPlaced", RoundID: big.NewInt(1), Player: player, Amount: big.NewInt(100), Deadline: big.NewInt(301)},
		{Name: "RoundSettled", RoundID: big.NewInt(1), Player: player, Secret: secret, Payout: big.NewInt(200), Result: 0},
		{Name: "RoundOpened", RoundID: big.NewInt(2), Commitment: common.Hash{2}},
		{Name: "BetPlaced", RoundID: big.NewInt(2), Player: player, Amount: big.NewInt(100), Deadline: big.NewInt(301)},
		{Name: "BetRefunded", RoundID: big.NewInt(2), Player: player, Amount: big.NewInt(100)},
		{Name: "Deposited", Player: player, Amount: big.NewInt(500)},
		{Name: "Withdrawn", Player: player, Amount: big.NewInt(300)},
		{Name: "Funded", Player: common.Address{9}, Amount: big.NewInt(1000)},
	}
	for i, event := range items {
		event.BlockNumber = 3
		event.BlockHash = batch.BlockHash
		event.TxHash = common.Hash{byte(i) + 1}
		event.LogIndex = uint(i)
		batch.Events = append(batch.Events, event)
	}
	batch.Events = batch.Events[1:]
	if err := store.SaveEventBatch(t.Context(), batch); err != nil {
		t.Fatal(err)
	}
	return store, player
}

func TestHistoryReturnsOnlyVerifiedPublicSettlementSecret(t *testing.T) {
	store, player := completedHistory(t)
	page, err := store.BetHistory(t.Context(), BetQuery{Player: player, Limit: 20, Through: 3})
	if err != nil {
		t.Fatal(err)
	}
	settled := page.Outcomes["1"]
	refunded := page.Outcomes["2"]
	if settled.Status != "settled" || settled.Secret == nil || *settled.Secret != (common.Hash{7}) || !settled.CommitmentVerified || settled.Payout.String() != "200" {
		t.Fatalf("settled=%+v", settled)
	}
	if refunded.Status != "refunded" || refunded.Secret != nil || refunded.Refund.String() != "100" {
		t.Fatalf("refunded=%+v", refunded)
	}
	if _, err := store.db.Exec("UPDATE casino_events SET payload=json_set(payload,'$.Secret',?) WHERE json_extract(payload,'$.Name')='RoundSettled'", common.Hash{8}.Hex()); err != nil {
		t.Fatal(err)
	}
	if _, err := store.BetHistory(t.Context(), BetQuery{Player: player, Limit: 20, Through: 3}); err == nil {
		t.Fatal("wrong public secret accepted")
	}
}

func TestStatisticsKeepsAwardedDepositedAndWithdrawnAmountsSeparate(t *testing.T) {
	store, player := completedHistory(t)
	stats, err := store.Statistics(t.Context(), StatsQuery{Through: 3})
	if err != nil {
		t.Fatal(err)
	}
	if stats.Bets != 2 || stats.Settled != 1 || stats.Wins != 1 || stats.Refunded != 1 || stats.Turnover.String() != "200" || stats.Payouts.String() != "200" || stats.Refunds.String() != "100" || stats.Deposited.String() != "500" || stats.Withdrawn.String() != "300" || stats.BankFunded.String() != "1000" {
		t.Fatalf("stats=%+v", stats)
	}
	stats, err = store.Statistics(t.Context(), StatsQuery{Through: 3, Player: player})
	if err != nil || stats.BankFunded.Sign() != 0 || stats.Bets != 2 {
		t.Fatalf("stats=%+v err=%v", stats, err)
	}
	stats, err = store.Statistics(t.Context(), StatsQuery{Through: 3, Player: common.Address{4}})
	if err != nil || stats.Bets != 0 || stats.Turnover.Sign() != 0 {
		t.Fatalf("stats=%+v err=%v", stats, err)
	}
}

func TestHistoryAndStatisticsRejectContradictoryOutcomes(t *testing.T) {
	for _, query := range []string{
		"UPDATE casino_events SET payload=json_set(payload,'$.Payout',999) WHERE json_extract(payload,'$.Name')='RoundSettled'",
		"UPDATE casino_events SET payload=json_set(payload,'$.Amount',1) WHERE json_extract(payload,'$.Name')='BetRefunded'",
		"UPDATE casino_events SET payload=json_set(payload,'$.RoundID',1) WHERE json_extract(payload,'$.Name')='BetRefunded'",
		"DELETE FROM casino_events WHERE json_extract(payload,'$.Name')='RoundOpened' AND json_extract(payload,'$.RoundID')=1",
	} {
		store, player := completedHistory(t)
		if _, err := store.db.Exec(query); err != nil {
			t.Fatal(err)
		}
		if _, err := store.BetHistory(t.Context(), BetQuery{Player: player, Limit: 20, Through: 3}); err == nil {
			t.Fatal("accepted contradictory history")
		}
		if _, err := store.Statistics(t.Context(), StatsQuery{Through: 3}); err == nil {
			t.Fatal("accepted contradictory statistics")
		}
	}
}

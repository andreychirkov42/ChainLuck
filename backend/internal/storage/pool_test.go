package storage

import (
	"math/big"
	"path/filepath"
	"testing"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/andreychirkov42/ChainLuck/backend/internal/secrets"
	"github.com/ethereum/go-ethereum/common"
)

func TestRoundPoolDistinguishesFreeUsedAndPending(t *testing.T) {
	store := openTestStore(t, filepath.Join(t.TempDir(), "pool.db"))
	batch := eventBatch()
	second := batch.Events[0]
	second.RoundID = big.NewInt(2)
	second.Commitment = common.Hash{2}
	second.LogIndex = 1
	bet := casino.Event{Name: "BetPlaced", RoundID: big.NewInt(1), Player: common.Address{1}, Amount: big.NewInt(1), Deadline: big.NewInt(301),
		BlockNumber: 1, BlockHash: second.BlockHash, TxHash: common.Hash{3}, LogIndex: 2}
	batch.Events = append(batch.Events, second, bet)
	if err := store.SaveEventBatch(t.Context(), batch); err != nil {
		t.Fatal(err)
	}
	secret := secrets.Generate()
	if err := store.SaveSecret(t.Context(), secret); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveOpenRoundTransaction(t.Context(), secret.Hash(), 1, batch.Genesis, []byte{1}); err != nil {
		t.Fatal(err)
	}
	pool, err := store.RoundPool(t.Context())
	if err != nil || len(pool.Available) != 1 || pool.Available[0].RoundID.Int64() != 2 || len(pool.Pending) != 1 || pool.Pending[0] != secret.Hash() {
		t.Fatalf("pool=%v err=%v", pool, err)
	}
}

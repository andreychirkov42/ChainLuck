package rounds

import (
	"errors"
	"math/big"
	"testing"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

func TestWorkerRetriesWhenReceiptArrivesInNewBlock(t *testing.T) {
	f, n, o := setupReveal(t)
	hash, err := o.Reveal(t.Context(), big.NewInt(1), testRevealGas)
	if err != nil {
		t.Fatal(err)
	}
	network, err := o.network(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	n.receipt = &types.Receipt{TxHash: hash, Status: 1, BlockNumber: big.NewInt(2), BlockHash: common.Hash{2}}
	pending, err := o.pendingReveal(t.Context(), network, casino.Event{RoundID: big.NewInt(1), Commitment: f.hash})
	if pending || !errors.Is(err, ErrQueueChanged) || len(n.sends) != 1 {
		t.Fatalf("pending=%v err=%v", pending, err)
	}
}

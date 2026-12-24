package rounds

import (
	"errors"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

func TestRevealRetriesFutureReceiptWithoutNewSend(t *testing.T) {
	_, n, o := setupReveal(t)
	id := big.NewInt(1)
	hash, err := o.Reveal(t.Context(), id, testRevealGas)
	if err != nil {
		t.Fatal(err)
	}
	n.receipt = &types.Receipt{TxHash: hash, Status: 1, BlockNumber: big.NewInt(2), BlockHash: common.Hash{2}}
	got, err := o.Reveal(t.Context(), id, testRevealGas)
	if got != hash || !errors.Is(err, ErrQueueChanged) || len(n.sends) != 1 {
		t.Fatalf("hash=%v err=%v", got, err)
	}
}

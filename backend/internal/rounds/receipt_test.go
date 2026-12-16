package rounds

import (
	"context"
	"errors"
	"math/big"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

type receiptResult struct {
	receipt *types.Receipt
	err     error
}

func (result receiptResult) TransactionReceipt(context.Context, common.Hash) (*types.Receipt, error) {
	return result.receipt, result.err
}

func TestWaitReceiptChecksTransactionAndBlock(t *testing.T) {
	hash := common.HexToHash("0x01")
	valid := types.Receipt{TxHash: hash, Status: types.ReceiptStatusSuccessful, BlockNumber: big.NewInt(2), BlockHash: common.HexToHash("0x02")}
	for _, tc := range []struct {
		name   string
		change func(*types.Receipt)
	}{
		{"wrong_hash", func(r *types.Receipt) { r.TxHash = common.Hash{} }},
		{"failed", func(r *types.Receipt) { r.Status = types.ReceiptStatusFailed }},
		{"missing_block", func(r *types.Receipt) { r.BlockNumber = nil }},
		{"missing_block_hash", func(r *types.Receipt) { r.BlockHash = common.Hash{} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			receipt := valid
			tc.change(&receipt)
			if err := WaitReceipt(t.Context(), receiptResult{receipt: &receipt}, hash); err == nil {
				t.Fatal("accepted invalid receipt")
			}
		})
	}
	if err := WaitReceipt(t.Context(), receiptResult{receipt: &valid}, hash); err != nil {
		t.Fatal(err)
	}
	if err := WaitReceipt(t.Context(), receiptResult{}, hash); err == nil {
		t.Fatal("accepted missing receipt")
	}
}

func TestWaitReceiptHidesNodeResponse(t *testing.T) {
	hash := common.HexToHash("0x01")
	err := WaitReceipt(t.Context(), receiptResult{err: errors.New("private-token")}, hash)
	if err == nil || strings.Contains(err.Error(), "private-token") || !strings.Contains(err.Error(), hash.Hex()) {
		t.Fatalf("unsafe receipt error: %v", err)
	}
}

func TestWaitReceiptHonorsCancelledContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	hash := common.HexToHash("0x01")
	err := WaitReceipt(ctx, receiptResult{err: ethereum.NotFound}, hash)
	if !errors.Is(err, context.Canceled) || !strings.Contains(err.Error(), hash.Hex()) {
		t.Fatalf("WaitReceipt error = %v", err)
	}
}

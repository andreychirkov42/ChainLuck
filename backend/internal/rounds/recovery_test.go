package rounds

import (
	"context"
	"database/sql"
	"errors"
	"math/big"
	"testing"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/andreychirkov42/ChainLuck/backend/internal/storage"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

func TestInsufficientGasNeverSavesReveal(t *testing.T) {
	f, n, o := setupReveal(t)
	if _, err := o.Reveal(t.Context(), big.NewInt(1), 21000); err == nil {
		t.Error("accepted insufficient gas")
	}
	if _, err := f.store.RevealTransaction(t.Context(), f.hash); !errors.Is(err, sql.ErrNoRows) || len(n.sends) != 0 {
		t.Fatal("invalid reveal persisted or sent")
	}
}

func savedReveal(t *testing.T) (*roundTest, *revealNode, Opener, casino.Event) {
	t.Helper()
	f, n, o := setupReveal(t)
	n.nonce++
	event := workerOpeningEvent(t, f)
	bet := casino.Event{Name: "BetPlaced", RoundID: event.RoundID, Player: common.BigToAddress(big.NewInt(1)),
		Amount: big.NewInt(100), Deadline: big.NewInt(301), BlockNumber: 1, BlockHash: event.BlockHash,
		TxHash: common.Hash{2}, LogIndex: 1}
	workerBatch(t, f, []casino.Event{event, bet})
	hash, err := o.Reveal(t.Context(), event.RoundID, testRevealGas)
	if err != nil {
		t.Fatal(err)
	}
	n.receipt = &types.Receipt{TxHash: hash, BlockNumber: big.NewInt(1), BlockHash: event.BlockHash}
	n.nonce++
	n.sends = nil
	return f, n, o, event
}

func TestRefundAfterFailedRevealAllowsNextOpening(t *testing.T) {
	f, n, o, event := savedReveal(t)
	n.status = casino.BetRefunded
	n.beforeSend = func(tx *types.Transaction) {
		n.receipt = &types.Receipt{TxHash: tx.Hash(), Status: 1, BlockNumber: big.NewInt(1), BlockHash: event.BlockHash}
	}
	result, err := o.Process(t.Context(), 1, testRevealGas)
	if err != nil || result.Action != "opened" || len(n.sends) != 1 || n.sends[0].Nonce() != n.nonce {
		t.Fatalf("result=%v sends=%d err=%v", result, len(n.sends), err)
	}
	if _, err := f.store.RevealTransaction(t.Context(), f.hash); err != nil {
		t.Fatal("lost original transaction", err)
	}
}

func TestConfirmedRevealLeavesRecoveryQueueAfterRestart(t *testing.T) {
	f, n, o, event := savedReveal(t)
	n.receipt.Status = types.ReceiptStatusSuccessful
	n.status = casino.BetSettled
	network, err := o.network(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if pending, err := o.pendingReveal(t.Context(), network, event); err != nil || pending {
		t.Fatalf("pending=%v err=%v", pending, err)
	}
	if err := f.store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err := storage.Open(t.Context(), f.path)
	if err != nil {
		t.Fatal(err)
	}
	f.store = store
	pool, err := store.RoundPool(t.Context())
	if err != nil || len(pool.Reveals) != 0 {
		t.Fatalf("already checked reveals=%d err=%v", len(pool.Reveals), err)
	}
}

func TestFailedRevealNeedsCanonicalReceiptAndFinalBet(t *testing.T) {
	for _, name := range []string{"wrong block", "still active", "future", "wrong commitment"} {
		t.Run(name, func(t *testing.T) {
			f, n, o, event := savedReveal(t)
			n.status = casino.BetRefunded
			switch name {
			case "wrong block":
				n.receipt.BlockHash = common.Hash{8}
			case "still active":
				n.status = casino.BetActive
			case "future":
				n.receipt.BlockNumber = big.NewInt(2)
			case "wrong commitment":
				n.commitment = common.Hash{9}
			}
			network, err := o.network(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			if _, err := o.pendingReveal(t.Context(), network, event); err == nil {
				t.Fatal("unexpected confirmation")
			}
			pool, err := f.store.RoundPool(t.Context())
			if err != nil || len(pool.Reveals) != 1 {
				t.Fatalf("lost unconfirmed reveal: %v", err)
			}
		})
	}
}

type failedReceiptNode struct{ *revealNode }

func (n failedReceiptNode) SendTransaction(ctx context.Context, tx *types.Transaction) error {
	n.receipt = &types.Receipt{TxHash: tx.Hash(), BlockNumber: big.NewInt(1), BlockHash: n.opening.BlockHash}
	return n.revealNode.SendTransaction(ctx, tx)
}

func TestWorkerRechecksMinedFailureInsteadOfStopping(t *testing.T) {
	_, n, o := setupReveal(t)
	o.client = failedReceiptNode{n}
	network, err := o.network(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	_, err = o.revealWorkerRound(t.Context(), network, big.NewInt(1), testRevealGas)
	if !errors.Is(err, ErrQueueChanged) || len(n.sends) != 1 {
		t.Fatalf("sends=%d err=%v", len(n.sends), err)
	}
}

func TestExpiredRevealRetiredOnlyWhenMissingAndNonceFree(t *testing.T) {
	for _, name := range []string{"missing", "in pool", "nonce occupied", "confirmed nonce"} {
		t.Run(name, func(t *testing.T) {
			f, n, o, event := savedReveal(t)
			txHash := n.receipt.TxHash
			n.receipt = nil
			n.status = casino.BetRefunded
			if name == "missing" || name == "in pool" {
				n.nonce--
			}
			if name == "in pool" {
				record, err := f.store.RevealTransaction(t.Context(), f.hash)
				if err != nil {
					t.Fatal(err)
				}
				tx := new(types.Transaction)
				if err := tx.UnmarshalBinary(record.Raw); err != nil || tx.Hash() != txHash {
					t.Fatal("invalid fixture")
				}
				n.known, n.sends = true, []*types.Transaction{tx}
			}
			if name == "confirmed nonce" {
				n.confirmedNonce = n.nonce
			}
			network, err := o.network(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			pending, err := o.pendingReveal(t.Context(), network, event)
			_, readErr := f.store.RevealTransaction(t.Context(), f.hash)
			shouldRetire := name == "missing" || name == "confirmed nonce"
			if pending || shouldRetire && (err != nil || !errors.Is(readErr, sql.ErrNoRows)) ||
				!shouldRetire && (!errors.Is(err, ErrQueueChanged) || readErr != nil) {
				t.Fatalf("pending=%v err=%v readErr=%v", pending, err, readErr)
			}
		})
	}
}

func TestEarlierOpeningPrecedesExpiredReveal(t *testing.T) {
	f, n, o, _ := savedReveal(t)
	if _, err := f.store.PrepareSecrets(t.Context(), 1); err != nil {
		t.Fatal(err)
	}
	hashes, err := f.store.Hashes(t.Context())
	if err != nil || len(hashes) != 1 {
		t.Fatalf("hashes=%v err=%v", hashes, err)
	}
	n.nonce = 10
	hash, err := o.Open(t.Context(), hashes[0])
	if err != nil {
		t.Fatal(err)
	}
	n.sends, n.receipt, n.status = nil, nil, casino.BetRefunded
	n.beforeSend = func(tx *types.Transaction) {
		n.receipt = &types.Receipt{TxHash: tx.Hash(), Status: 1, BlockNumber: big.NewInt(1), BlockHash: n.opening.BlockHash}
	}
	result, err := o.Process(t.Context(), 1, testRevealGas)
	if err != nil || result.TxHash != hash || len(n.sends) != 1 {
		t.Fatalf("result=%v sends=%d err=%v", result, len(n.sends), err)
	}
}

func TestWorkerDoesNotSendHigherNonceAcrossGap(t *testing.T) {
	_, n, o, _ := savedReveal(t)
	n.receipt = nil
	n.nonce = 10
	n.beforeSend = func(tx *types.Transaction) {
		n.receipt = &types.Receipt{TxHash: tx.Hash(), Status: 1, BlockNumber: big.NewInt(1), BlockHash: n.opening.BlockHash}
	}
	result, err := o.Process(t.Context(), 1, testRevealGas)
	if err != nil || len(n.sends) != 1 || n.sends[0].Nonce() != n.nonce || result.Action != "opened" {
		t.Fatalf("result=%v sends=%d err=%v", result, len(n.sends), err)
	}
}

func TestWorkerRechecksHeadBeforeSigning(t *testing.T) {
	f, n, o := setupReveal(t)
	network, err := o.network(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	node := &queueNode{revealNode: n, head: &types.Header{Number: big.NewInt(2), Time: 302}}
	o.client = node
	_, err = o.revealWorkerRound(t.Context(), network, big.NewInt(1), testRevealGas)
	if !errors.Is(err, ErrQueueChanged) || len(n.sends) != 0 {
		t.Fatalf("sends=%d err=%v", len(n.sends), err)
	}
	if _, err := f.store.RevealTransaction(t.Context(), f.hash); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("unexpected saved record: %v", err)
	}
}

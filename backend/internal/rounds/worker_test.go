package rounds

import (
	"context"
	"errors"
	"math/big"
	"testing"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/andreychirkov42/ChainLuck/backend/internal/storage"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

func workerBatch(t *testing.T, f *roundTest, events []casino.Event) {
	t.Helper()
	genesis, err := f.node.HeaderByNumber(t.Context(), big.NewInt(0))
	if err != nil {
		t.Fatal(err)
	}
	head, err := f.node.HeaderByNumber(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	batch := storage.EventBatch{Genesis: genesis.Hash(), Address: f.address, To: 1, BlockHash: head.Hash(), Events: events}
	if err := f.store.SaveEventBatch(t.Context(), batch); err != nil {
		t.Fatal(err)
	}
}

func workerOpeningEvent(t *testing.T, f *roundTest) casino.Event {
	t.Helper()
	header, err := f.node.HeaderByNumber(t.Context(), big.NewInt(1))
	if err != nil {
		t.Fatal(err)
	}
	record, err := f.store.OpenRoundTransaction(t.Context(), f.hash)
	if err != nil {
		t.Fatal(err)
	}
	var tx types.Transaction
	if err := tx.UnmarshalBinary(record.Raw); err != nil {
		t.Fatal(err)
	}
	return casino.Event{Name: "RoundOpened", RoundID: big.NewInt(1), Commitment: f.hash, BlockNumber: 1, BlockHash: header.Hash(), TxHash: tx.Hash()}
}

func TestProcessRestoresSavedOpeningBeforeNewTransactions(t *testing.T) {
	f := setupRound(t)
	if _, err := f.open(t); err != nil {
		t.Fatal(err)
	}
	previous := f.node.sends[0].Hash()
	f.node.sends = nil
	f.node.nonce++
	workerBatch(t, f, []casino.Event{})
	f.node.beforeSend = func(tx *types.Transaction) {
		head, _ := f.node.HeaderByNumber(t.Context(), big.NewInt(1))
		f.node.receipt = &types.Receipt{TxHash: tx.Hash(), BlockNumber: big.NewInt(1), BlockHash: head.Hash(), Status: 1}
	}
	opener, err := New(f.node, f.store, f.address, f.key)
	if err != nil {
		t.Fatal(err)
	}
	result, err := opener.Process(t.Context(), 10, 300000)
	if err != nil || result.Action != "recovered" || result.TxHash != previous || len(f.node.sends) != 1 {
		t.Fatalf("result=%v sends=%d err=%v", result, len(f.node.sends), err)
	}
}

func TestProcessRefillsMissingPoolAndRemainsIdleWhenFull(t *testing.T) {
	f, n, opener := setupReveal(t)
	event := workerOpeningEvent(t, f)
	workerBatch(t, f, []casino.Event{event})
	n.status = casino.BetNone
	result, err := opener.Process(t.Context(), 1, 300000)
	if err != nil || result.Action != "idle" || len(n.sends) != 0 {
		t.Fatalf("result=%v err=%v", result, err)
	}
	n.beforeSend = func(tx *types.Transaction) {
		n.receipt = &types.Receipt{TxHash: tx.Hash(), BlockNumber: big.NewInt(1), BlockHash: event.BlockHash, Status: 1}
	}
	result, err = opener.Process(t.Context(), 2, 300000)
	if err != nil || result.Action != "opened" || len(n.sends) != 1 {
		t.Fatalf("result=%v err=%v", result, err)
	}
}

func TestProcessRevealsBeforeRefillingAndDoesNotEstimateSecret(t *testing.T) {
	f, n, opener := setupReveal(t)
	opening := workerOpeningEvent(t, f)
	bet := casino.Event{Name: "BetPlaced", RoundID: big.NewInt(1), Player: common.BigToAddress(big.NewInt(1)), Amount: big.NewInt(100), Deadline: big.NewInt(301),
		BlockNumber: 1, BlockHash: opening.BlockHash, TxHash: common.Hash{2}, LogIndex: 1}
	workerBatch(t, f, []casino.Event{opening, bet})
	assertSavedBeforeSend(t, f, n)
	n.beforeSend = func(tx *types.Transaction) {
		if _, err := f.store.RevealTransaction(t.Context(), f.hash); err != nil {
			t.Fatal(err)
		}
		n.receipt = &types.Receipt{TxHash: tx.Hash(), BlockNumber: big.NewInt(1), BlockHash: opening.BlockHash, Status: 1}
		n.status = casino.BetSettled
	}
	result, err := opener.Process(t.Context(), 10, 300000)
	if err != nil || result.Action != "revealed" || len(n.sends) != 1 || n.estimates != 0 {
		t.Fatalf("result=%v estimate=%d err=%v", result, n.estimates, err)
	}
}

func TestProcessRejectsInvalidSettingsOrOwnerBeforeWriting(t *testing.T) {
	f, n, opener := setupReveal(t)
	workerBatch(t, f, []casino.Event{workerOpeningEvent(t, f)})
	for _, item := range []struct {
		size int
		gas  uint64
	}{{0, 300000}, {101, 300000}, {1, 0}, {1, 3000001}} {
		if _, err := opener.Process(t.Context(), item.size, item.gas); err == nil {
			t.Fatal("accepted invalid settings")
		}
	}
	n.owner = common.Address{7}
	if _, err := opener.Process(t.Context(), 1, 300000); err == nil || len(n.sends) != 0 {
		t.Fatal("wrong owner sent transaction")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := opener.Process(ctx, 1, 300000); !errors.Is(err, context.Canceled) {
		t.Fatalf("error=%v", err)
	}
}

func TestProcessRecoversSameRevealAfterLostSendResponse(t *testing.T) {
	f, n, opener := setupReveal(t)
	opening := workerOpeningEvent(t, f)
	bet := casino.Event{Name: "BetPlaced", RoundID: big.NewInt(1), Player: common.BigToAddress(big.NewInt(1)), Amount: big.NewInt(100), Deadline: big.NewInt(301),
		BlockNumber: 1, BlockHash: opening.BlockHash, TxHash: common.Hash{2}, LogIndex: 1}
	workerBatch(t, f, []casino.Event{opening, bet})
	n.sendErr = errors.New("private-token")
	first, err := opener.Process(t.Context(), 10, 300000)
	if err == nil || len(n.sends) != 1 {
		t.Fatalf("result=%v err=%v", first, err)
	}
	n.sendErr = nil
	n.beforeSend = func(tx *types.Transaction) {
		n.receipt = &types.Receipt{TxHash: tx.Hash(), BlockNumber: big.NewInt(1), BlockHash: opening.BlockHash, Status: 1}
		n.status = casino.BetSettled
	}
	second, err := opener.Process(t.Context(), 10, 300000)
	if err != nil || second.TxHash != first.TxHash || len(n.sends) != 2 || n.estimates != 0 {
		t.Fatalf("result=%v err=%v", second, err)
	}
	if n.sends[0].Nonce() != n.sends[1].Nonce() {
		t.Fatal("recovery allocated a new nonce")
	}
}

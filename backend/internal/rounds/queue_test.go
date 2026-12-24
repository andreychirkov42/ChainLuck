package rounds

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"math/big"
	"strings"
	"testing"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/andreychirkov42/ChainLuck/backend/internal/secrets"
	"github.com/andreychirkov42/ChainLuck/backend/internal/storage"
	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

type queueNode struct {
	*revealNode
	second        common.Hash
	secondOpening *types.Receipt
	reads         int
	shouldMove    bool
	head          *types.Header
	shouldAdvance bool
	shouldRevert  bool
	initialHead   *types.Header
	latestReads   int
}

func (n *queueNode) HeaderByNumber(ctx context.Context, number *big.Int) (*types.Header, error) {
	if number == nil && n.initialHead != nil {
		n.latestReads++
		if n.latestReads == 1 || n.latestReads == 4 {
			return n.initialHead, nil
		}
	}
	if number == nil && n.head != nil {
		header := n.head
		if n.shouldRevert && n.reads == 2 {
			n.head = nil
		}
		return header, nil
	}
	header, err := n.revealNode.HeaderByNumber(ctx, number)
	if number == nil && n.shouldAdvance && n.reads == 1 {
		n.head = &types.Header{Number: big.NewInt(2), Time: header.Time}
	}
	return header, err
}

func (n *queueNode) CallContract(ctx context.Context, msg ethereum.CallMsg, block *big.Int) ([]byte, error) {
	if bytes.Equal(msg.Data, crypto.Keccak256([]byte("roundCount()"))[:4]) {
		return common.BigToHash(big.NewInt(2)).Bytes(), nil
	}
	if len(msg.Data) == 36 && new(big.Int).SetBytes(msg.Data[4:]).Int64() == 2 &&
		bytes.Equal(msg.Data[:4], crypto.Keccak256([]byte("commitments(uint256)"))[:4]) {
		return n.second.Bytes(), nil
	}
	return n.revealNode.CallContract(ctx, msg, block)
}

func (n *queueNode) TransactionReceipt(ctx context.Context, hash common.Hash) (*types.Receipt, error) {
	n.reads++
	if n.shouldMove && n.reads == 2 {
		n.genesisTime++
	}
	if n.secondOpening != nil && hash == n.secondOpening.TxHash {
		return n.secondOpening, nil
	}
	return n.revealNode.TransactionReceipt(ctx, hash)
}

func setupQueue(t *testing.T) (*roundTest, *queueNode, Opener) {
	t.Helper()
	f, n, o := setupReveal(t)
	secret := secrets.Generate()
	if err := f.store.SaveSecret(t.Context(), secret); err != nil {
		t.Fatal(err)
	}
	hash, err := o.Open(t.Context(), secret.Hash())
	if err != nil {
		t.Fatal(err)
	}
	n.nonce++
	opening := *n.opening
	opening.TxHash = hash
	event := *n.opening.Logs[0]
	event.TxHash = hash
	event.Index = 1
	event.Data = secret.Hash().Bytes()
	event.Topics = append([]common.Hash(nil), event.Topics...)
	event.Topics[1] = common.BigToHash(big.NewInt(2))
	opening.Logs = []*types.Log{&event}
	node := &queueNode{revealNode: n, second: secret.Hash(), secondOpening: &opening}
	genesis, err := node.HeaderByNumber(t.Context(), big.NewInt(0))
	if err != nil {
		t.Fatal(err)
	}
	events := []casino.Event{}
	for i := range 2 {
		events = append(events, casino.Event{Name: "BetPlaced", RoundID: big.NewInt(int64(i) + 1), Player: common.BigToAddress(big.NewInt(1)),
			Amount: big.NewInt(100), Deadline: big.NewInt(n.deadline), BlockNumber: 1, BlockHash: opening.BlockHash, LogIndex: uint(i) + 2, TxHash: common.BigToHash(big.NewInt(int64(i) + 100))})
	}
	batch := storage.EventBatch{Genesis: genesis.Hash(), Address: f.address, To: 1, BlockHash: opening.BlockHash, Events: events}
	if err := f.store.SaveEventBatch(t.Context(), batch); err != nil {
		t.Fatal(err)
	}
	o, err = New(node, f.store, f.address, f.key)
	if err != nil {
		t.Fatal(err)
	}
	node.sends = nil
	node.estimates = 0
	return f, node, o
}

func TestCheckQueueAfterRestartValidatesEveryRoundWithoutSending(t *testing.T) {
	f, n, _ := setupQueue(t)
	if err := f.store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err := storage.Open(t.Context(), f.path)
	if err != nil {
		t.Fatal(err)
	}
	f.store = store
	o, err := New(n, store, f.address, f.key)
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		events, err := o.CheckQueue(t.Context())
		if err != nil || len(events) != 2 || events[0].RoundID.Int64() != 1 || events[1].RoundID.Int64() != 2 {
			t.Fatalf("queue=%v err=%v", events, err)
		}
	}
	if n.reads != 4 || len(n.sends) != 0 || n.estimates != 0 {
		t.Fatal("not every round checked or unexpected transaction")
	}
	for _, hash := range []common.Hash{f.hash, n.second} {
		if _, err := store.RevealTransaction(t.Context(), hash); !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("saved reveal: %v", err)
		}
	}
}

func TestCheckQueueRejectsWholeResultIfSecondRoundIsNotReady(t *testing.T) {
	for _, name := range []string{"receipt", "key", "block", "between rounds", "temporary block", "canceled"} {
		t.Run(name, func(t *testing.T) {
			f, n, o := setupQueue(t)
			ctx := t.Context()
			switch name {
			case "receipt":
				n.secondOpening = nil
			case "key":
				n.owner = common.Address{7}
			case "block":
				n.shouldMove = true
			case "between rounds":
				n.shouldAdvance = true
			case "temporary block":
				n.shouldAdvance = true
				n.shouldRevert = true
			case "canceled":
				canceled, cancel := context.WithCancel(ctx)
				cancel()
				ctx = canceled
			}
			got, err := o.CheckQueue(ctx)
			if err == nil || got != nil || len(n.sends) != 0 || n.estimates != 0 {
				t.Fatalf("queue=%v err=%v", got, err)
			}
			if name == "receipt" && (!strings.Contains(err.Error(), "раунд 2") || n.reads != 2) {
				t.Fatalf("error=%v reads=%d", err, n.reads)
			}
			if (name == "between rounds" || name == "temporary block") && (n.reads != 2 || !strings.Contains(err.Error(), "последний блок изменился")) {
				t.Fatalf("error=%v reads=%d", err, n.reads)
			}
			if name == "canceled" && !errors.Is(err, context.Canceled) {
				t.Fatalf("error=%v", err)
			}
			if _, err := f.store.RevealTransaction(t.Context(), f.hash); !errors.Is(err, sql.ErrNoRows) {
				t.Fatalf("saved reveal: %v", err)
			}
		})
	}
}

func TestCheckQueueExcludesFinishedBets(t *testing.T) {
	for _, status := range []byte{casino.BetSettled, casino.BetRefunded} {
		t.Run(big.NewInt(int64(status)).String(), func(t *testing.T) {
			_, n, o := setupQueue(t)
			n.status = status
			events, err := o.CheckQueue(t.Context())
			if err != nil || len(events) != 0 || n.reads != 0 {
				t.Fatalf("queue=%v err=%v", events, err)
			}
		})
	}
}

func TestCheckQueueExpiryRequiresCurrentEventCursor(t *testing.T) {
	f, n, o := setupQueue(t)
	n.head = &types.Header{Number: big.NewInt(2), Time: 302}
	if got, err := o.CheckQueue(t.Context()); err == nil || got != nil {
		t.Fatalf("queue=%v err=%v", got, err)
	}
	cursor, err := f.store.EventCursor(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	batch := storage.EventBatch{Genesis: cursor.Genesis, Address: f.address, From: 2, To: 2, PreviousBlockHash: cursor.BlockHash, BlockHash: n.head.Hash(), Events: []casino.Event{}}
	if err := f.store.SaveEventBatch(t.Context(), batch); err != nil {
		t.Fatal(err)
	}
	if got, err := o.CheckQueue(t.Context()); err != nil || len(got) != 0 || n.reads != 0 {
		t.Fatalf("queue=%v err=%v", got, err)
	}
}

func TestCheckQueueRejectsCursorFromTemporaryHead(t *testing.T) {
	f, n, o := setupQueue(t)
	initial, err := n.HeaderByNumber(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	n.head = &types.Header{Number: big.NewInt(2), Time: 302}
	cursor, err := f.store.EventCursor(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	batch := storage.EventBatch{Genesis: cursor.Genesis, Address: f.address, From: 2, To: 2, PreviousBlockHash: cursor.BlockHash, BlockHash: n.head.Hash(), Events: []casino.Event{}}
	if err := f.store.SaveEventBatch(t.Context(), batch); err != nil {
		t.Fatal(err)
	}
	n.initialHead = initial
	got, err := o.CheckQueue(t.Context())
	if err == nil || got != nil || n.reads != 0 {
		t.Fatalf("queue=%v err=%v reads=%d", got, err, n.reads)
	}
}

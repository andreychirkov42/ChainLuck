package rounds

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"math/big"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/andreychirkov42/ChainLuck/backend/internal/storage"
	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

type pendingNode struct {
	head    *types.Header
	genesis *types.Header
	bets    map[string]casino.Event
	status  map[string]uint8
	changed bool
	calls   int
}

func (n *pendingNode) HeaderByNumber(_ context.Context, block *big.Int) (*types.Header, error) {
	if block != nil && block.Sign() == 0 {
		return n.genesis, nil
	}
	if n.changed && n.calls > 0 {
		return &types.Header{Number: n.head.Number, Time: n.head.Time + 1}, nil
	}
	return n.head, nil
}

func (n *pendingNode) CallContract(_ context.Context, msg ethereum.CallMsg, block *big.Int) ([]byte, error) {
	n.calls++
	if block == nil || block.Cmp(n.head.Number) != 0 || len(msg.Data) != 36 {
		return nil, errors.New("wrong query")
	}
	id := new(big.Int).SetBytes(msg.Data[4:]).String()
	event, ok := n.bets[id]
	if !ok {
		return nil, errors.New("private-token")
	}
	if bytes.Equal(msg.Data[:4], crypto.Keccak256([]byte("commitments(uint256)"))[:4]) {
		return common.BigToHash(event.RoundID).Bytes(), nil
	}
	data := common.LeftPadBytes(event.Player.Bytes(), 32)
	data = append(data, common.BigToHash(event.Amount).Bytes()...)
	data = append(data, event.PlayerSeed[:]...)
	data = append(data, common.BigToHash(event.Deadline).Bytes()...)
	data = append(data, common.LeftPadBytes([]byte{n.status[id]}, 32)...)
	data = append(data, common.LeftPadBytes([]byte{event.Game}, 32)...)
	return append(data, common.LeftPadBytes([]byte{event.Choice}, 32)...), nil
}

func pendingFixture(t *testing.T, deadlines ...int64) (*pendingNode, *storage.Store, common.Address) {
	t.Helper()
	n := &pendingNode{genesis: &types.Header{Number: big.NewInt(0)}, head: &types.Header{Number: big.NewInt(5), Time: 100},
		bets: make(map[string]casino.Event), status: make(map[string]uint8)}
	address := common.Address{1}
	batch := storage.EventBatch{Genesis: n.genesis.Hash(), Address: address, To: 5, BlockHash: n.head.Hash(), Events: []casino.Event{}}
	for i, deadline := range deadlines {
		id := big.NewInt(int64(i) + 1)
		event := casino.Event{Name: "BetPlaced", RoundID: id, Player: common.Address{9}, Amount: big.NewInt(7),
			PlayerSeed: common.Hash{6}, Deadline: big.NewInt(deadline), BlockNumber: 5, BlockHash: n.head.Hash(), LogIndex: uint(i), TxHash: common.BigToHash(id)}
		if deadline == -1 {
			event.Deadline = new(big.Int).Lsh(big.NewInt(1), 200)
		}
		batch.Events = append(batch.Events, event)
		n.bets[id.String()] = event
		n.status[id.String()] = casino.BetActive
	}
	path := filepath.Join(t.TempDir(), "queue.db")
	db, err := storage.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(db.SaveEventBatch(t.Context(), batch), db.Close()); err != nil {
		t.Fatal(err)
	}
	db, err = storage.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	return n, db, address
}

func TestPendingBetsAfterRestartUseChainTimeAndDeadlineOrder(t *testing.T) {
	n, db, address := pendingFixture(t, 200, 101, 100, 99, 101, 110, 120, -1)
	n.status["6"] = casino.BetSettled
	n.status["7"] = casino.BetRefunded
	delete(n.bets, "4")
	for range 2 {
		got, err := PendingBets(t.Context(), n, db, address)
		if err != nil || len(got) != 5 {
			t.Fatalf("queue=%v err=%v", got, err)
		}
		for i, id := range []int64{3, 2, 5, 1, 8} {
			if got[i].RoundID.Cmp(big.NewInt(id)) != 0 {
				t.Fatalf("wrong order at %d", i)
			}
		}
	}
	if cursor, err := db.EventCursor(t.Context()); err != nil || cursor.BlockNumber != 5 {
		t.Fatal("cursor changed")
	}
}

func TestPendingBetsSkipsFinishedRoundsBeforeRPC(t *testing.T) {
	n, db, address := pendingFixture(t, 200, 201)
	previous := n.head.Hash()
	n.head = &types.Header{Number: big.NewInt(6), Time: 110}
	event := n.bets["1"]
	event.Name, event.Payout = "RoundSettled", big.NewInt(0)
	event.BlockNumber, event.BlockHash, event.TxHash = 6, n.head.Hash(), common.Hash{3}
	batch := storage.EventBatch{Genesis: n.genesis.Hash(), Address: address, From: 6, To: 6,
		PreviousBlockHash: previous, BlockHash: n.head.Hash(), Events: []casino.Event{event}}
	if err := db.SaveEventBatch(t.Context(), batch); err != nil {
		t.Fatal(err)
	}
	delete(n.bets, "1")
	got, err := PendingBets(t.Context(), n, db, address)
	if err != nil || len(got) != 1 || got[0].RoundID.Int64() != 2 || n.calls != 2 {
		t.Fatalf("queue=%v calls=%d err=%v", got, n.calls, err)
	}
}

func TestPendingBetsRejectsStaleOrPartialResults(t *testing.T) {
	for _, name := range []string{"ahead", "behind", "genesis", "address", "replaced", "during read", "rpc", "player", "seed", "amount", "deadline"} {
		t.Run(name, func(t *testing.T) {
			n, db, address := pendingFixture(t, 101, 102)
			event := n.bets["2"]
			switch name {
			case "ahead":
				n.head.Number = big.NewInt(6)
			case "behind":
				n.head.Number = big.NewInt(4)
			case "genesis":
				n.genesis.Time++
			case "address":
				address[2]++
			case "replaced":
				n.head.Time++
			case "during read":
				n.changed = true
			case "player":
				event.Player[0]++
			case "seed":
				event.PlayerSeed[0]++
			case "amount":
				event.Amount = big.NewInt(42)
			case "deadline":
				event.Deadline = big.NewInt(103)
			}
			n.bets["2"] = event
			if name == "rpc" {
				delete(n.bets, "2")
			}
			got, err := PendingBets(t.Context(), n, db, address)
			if err == nil || got != nil || strings.Contains(err.Error(), "private-token") {
				t.Fatalf("queue=%v err=%v", got, err)
			}
		})
	}
}

func TestPendingBetsAcrossBatches(t *testing.T) {
	for _, id := range []string{"1", "2"} {
		t.Run(id, func(t *testing.T) {
			n, db, address := pendingFixture(t, 200)
			previous := n.head.Hash()
			n.head = &types.Header{Number: big.NewInt(1005), Time: 110}
			event := n.bets["1"]
			if id == "2" {
				event.RoundID = big.NewInt(2)
			}
			event.TxHash = common.Hash{2}
			event.BlockNumber = 1005
			event.BlockHash = n.head.Hash()
			n.bets[id] = event
			n.status[id] = casino.BetActive
			batch := storage.EventBatch{Genesis: n.genesis.Hash(), Address: address, From: 6, To: 1005, PreviousBlockHash: previous, BlockHash: n.head.Hash(), Events: []casino.Event{event}}
			if err := db.SaveEventBatch(t.Context(), batch); err != nil {
				t.Fatal(err)
			}
			got, err := PendingBets(t.Context(), n, db, address)
			if id == "1" {
				if err == nil || got != nil || !strings.Contains(err.Error(), "повторная") {
					t.Fatalf("queue=%v err=%v", got, err)
				}
				return
			}
			if err != nil || len(got) != 2 || got[0].BlockNumber != 5 || got[1].BlockNumber != 1005 {
				t.Fatalf("queue=%v err=%v", got, err)
			}
		})
	}
}

func TestPendingBetsDistinguishesEmptyFromUnsynced(t *testing.T) {
	n, db, address := pendingFixture(t)
	if got, err := PendingBets(t.Context(), n, db, address); err != nil || len(got) != 0 {
		t.Fatalf("queue=%v err=%v", got, err)
	}
	other, err := storage.Open(t.Context(), ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	_, err = PendingBets(t.Context(), n, other, address)
	if closeErr := other.Close(); closeErr != nil {
		t.Fatal(closeErr)
	}
	if !errors.Is(err, sql.ErrNoRows) || !strings.Contains(err.Error(), "sync-events") {
		t.Fatalf("error=%v", err)
	}
}

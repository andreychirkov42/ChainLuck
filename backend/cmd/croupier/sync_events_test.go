package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"math/big"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andreychirkov42/ChainLuck/backend/internal/storage"
	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/core/types"
)

func TestSyncEventsCommandStoresBlockZeroWithoutKey(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.db")
	t.Setenv("DB_PATH", path)
	t.Setenv("CROUPIER_PRIVATE_KEY", "")
	t.Setenv("CASINO_ADDRESS", betRPCLog().Address.Hex())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			ID     json.RawMessage
			Method string
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		var result any
		switch request.Method {
		case "eth_blockNumber":
			result = "0x0"
		case "eth_getBlockByNumber":
			result = scanHeader(0)
		case "eth_getLogs":
			result = []types.Log{}
		default:
			t.Errorf("unexpected RPC: %s", request.Method)
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": request.ID, "result": result}); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	t.Setenv("RPC_URL", server.URL)
	for _, command := range []string{"sync-events", "pending-bets"} {
		if err := runCommand([]string{command}); err != nil {
			t.Fatal(err)
		}
	}
	store := scanStore(t, path)
	cursor, err := store.EventCursor(t.Context())
	if err != nil || cursor.BlockNumber != 0 || cursor.Genesis != scanHeader(0).Hash() {
		t.Fatalf("cursor=%+v err=%v", cursor, err)
	}
}

func TestSyncEventsChecksSettingsBeforeRPC(t *testing.T) {
	t.Setenv("RPC_URL", "http://127.0.0.1:1")
	t.Setenv("DB_PATH", ":memory:")
	t.Setenv("CASINO_ADDRESS", "")
	if err := runCommand([]string{"sync-events"}); err == nil || !strings.Contains(err.Error(), "CASINO_ADDRESS") {
		t.Fatalf("address error=%v", err)
	}
	t.Setenv("CASINO_ADDRESS", betRPCLog().Address.Hex())
	if err := runCommand([]string{"sync-events"}); err == nil || !strings.Contains(err.Error(), "DB_PATH") {
		t.Fatalf("database error=%v", err)
	}
}

type brokenHeaderNode struct {
	*scanNode
	header *types.Header
	err    error
}

func (node brokenHeaderNode) HeaderByNumber(context.Context, *big.Int) (*types.Header, error) {
	return node.header, node.err
}

func TestSyncEventsRejectsMissingOrWrongGenesis(t *testing.T) {
	store := scanStore(t, filepath.Join(t.TempDir(), "events.db"))
	for _, node := range []brokenHeaderNode{
		{scanNode: &scanNode{}, err: errors.New("private-token")},
		{scanNode: &scanNode{}, header: nil},
		{scanNode: &scanNode{}, header: &types.Header{}},
		{scanNode: &scanNode{}, header: scanHeader(1)},
	} {
		err := syncEvents(t.Context(), node, store, betRPCLog().Address)
		if err == nil || strings.Contains(err.Error(), "private-token") || len(node.ranges) > 0 {
			t.Fatalf("error=%v requests=%v", err, node.ranges)
		}
	}
}

type scanNode struct {
	head        uint64
	ranges      [][2]uint64
	logs        []types.Log
	failLogs    bool
	changeBlock *uint64
}

func (node *scanNode) BlockNumber(context.Context) (uint64, error) { return node.head, nil }

func scanHeader(block uint64) *types.Header {
	return &types.Header{Number: new(big.Int).SetUint64(block), Difficulty: big.NewInt(1)}
}

func (node *scanNode) HeaderByNumber(_ context.Context, number *big.Int) (*types.Header, error) {
	header := scanHeader(number.Uint64())
	if node.changeBlock != nil && *node.changeBlock == number.Uint64() && len(node.ranges) > 0 {
		header.Extra = []byte{1}
	}
	return header, nil
}

func (node *scanNode) FilterLogs(_ context.Context, q ethereum.FilterQuery) ([]types.Log, error) {
	node.ranges = append(node.ranges, [2]uint64{q.FromBlock.Uint64(), q.ToBlock.Uint64()})
	if node.failLogs {
		return nil, errors.New("private-token")
	}
	return node.logs, nil
}

func scanStore(t *testing.T, path string) *storage.Store {
	t.Helper()
	store, err := storage.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Error(err)
		}
	})
	return store
}

func TestSyncEventsResumesAfterRestart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "events.db")
	bet := betRPCLog()
	bet.BlockNumber = 1000
	bet.BlockHash = scanHeader(1000).Hash()
	node := &scanNode{head: 1001, logs: []types.Log{}}
	t.Run("empty first batch", func(t *testing.T) {
		store := scanStore(t, path)
		if err := syncEvents(t.Context(), node, store, bet.Address); err != nil {
			t.Fatal(err)
		}
		cursor, err := store.EventCursor(t.Context())
		if err != nil || cursor.BlockNumber != 999 {
			t.Fatalf("cursor=%+v err=%v", cursor, err)
		}
	})
	store := scanStore(t, path)
	node.logs = []types.Log{bet}
	for range 2 {
		if err := syncEvents(t.Context(), node, store, bet.Address); err != nil {
			t.Fatal(err)
		}
	}
	if len(node.ranges) != 2 || node.ranges[0] != [2]uint64{0, 999} || node.ranges[1] != [2]uint64{1000, 1001} {
		t.Fatalf("requests=%v", node.ranges)
	}
	cursor, err := store.EventCursor(t.Context())
	if err != nil || cursor.BlockNumber != 1001 || cursor.BlockHash != scanHeader(1001).Hash() {
		t.Fatalf("cursor=%+v err=%v", cursor, err)
	}
	events, err := store.Events(t.Context(), 1000, 1001)
	if err != nil || len(events) != 1 || events[0].TxHash != bet.TxHash {
		t.Fatalf("events=%v err=%v", events, err)
	}
}

func TestSyncEventsRejectsChainChanges(t *testing.T) {
	store := scanStore(t, filepath.Join(t.TempDir(), "events.db"))
	bet := betRPCLog()
	bet.BlockHash = scanHeader(3).Hash()
	first := &scanNode{head: 3, logs: []types.Log{bet}}
	if err := syncEvents(t.Context(), first, store, bet.Address); err != nil {
		t.Fatal(err)
	}
	saved, err := store.EventCursor(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, block := range []uint64{0, 3, 7} {
		node := &scanNode{head: 7, logs: []types.Log{}, changeBlock: &block}
		if err := syncEvents(t.Context(), node, store, bet.Address); err == nil || len(node.ranges) != 1 {
			t.Fatalf("changed block %d: ranges=%v err=%v", block, node.ranges, err)
		}
		if got, err := store.EventCursor(t.Context()); err != nil || got != saved {
			t.Fatalf("cursor=%v err=%v", got, err)
		}
	}
	node := &scanNode{head: 2}
	if err := syncEvents(t.Context(), node, store, bet.Address); err == nil {
		t.Fatal("accepted shorter chain")
	}
	node.head = 3
	other := bet.Address
	other[0]++
	if err := syncEvents(t.Context(), node, store, other); err == nil {
		t.Fatal("accepted different contract")
	}
	node.changeBlock = &saved.BlockNumber
	node.ranges = first.ranges
	if err := syncEvents(t.Context(), node, store, bet.Address); err == nil {
		t.Fatal("accepted replaced tip")
	}
	if events, err := store.Events(t.Context(), 0, 7); err != nil || len(events) != 1 {
		t.Fatalf("events=%v err=%v", events, err)
	}
}

func TestSyncEventsRetriesUnconfirmedRange(t *testing.T) {
	store := scanStore(t, filepath.Join(t.TempDir(), "events.db"))
	bet := betRPCLog()
	for _, node := range []*scanNode{
		{head: math.MaxUint64},
		{head: 4, failLogs: true},
		{head: 4, logs: nil},
		{head: 4, logs: []types.Log{bet}},
	} {
		err := syncEvents(t.Context(), node, store, bet.Address)
		if err == nil || strings.Contains(err.Error(), "private-token") {
			t.Fatalf("error=%v", err)
		}
		if _, err := store.EventCursor(t.Context()); !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("cursor error=%v", err)
		}
	}
	bet.BlockHash = scanHeader(3).Hash()
	node := &scanNode{head: 4, logs: []types.Log{bet}}
	if err := syncEvents(t.Context(), node, store, bet.Address); err != nil {
		t.Fatal(err)
	}
	if len(node.ranges) != 1 || node.ranges[0] != [2]uint64{0, 4} {
		t.Fatalf("requests=%v", node.ranges)
	}
}

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/andreychirkov42/ChainLuck/backend/internal/rounds"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

func TestPollQueueWaitsUntilEventsCatchUp(t *testing.T) {
	store := scanStore(t, filepath.Join(t.TempDir(), "queue.db"))
	node := &scanNode{head: 1001, logs: []types.Log{}}
	calls := 0
	check := func(context.Context) error { calls++; return nil }
	for i := range 3 {
		if err := pollQueue(t.Context(), node, store, betRPCLog().Address, check); err != nil {
			t.Fatal(err)
		}
		expected := max(0, i)
		if calls != expected {
			t.Fatalf("checks=%d want=%d", calls, expected)
		}
	}
}

func TestWatchQueueRetriesSyncFailureBeforeChecking(t *testing.T) {
	store := scanStore(t, filepath.Join(t.TempDir(), "queue.db"))
	node := &scanNode{head: 1, failLogs: true, logs: []types.Log{}}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	attempts, checks := 0, 0
	err := watchEvents(ctx, func(ctx context.Context) error {
		attempts++
		err := pollQueue(ctx, node, store, betRPCLog().Address, func(context.Context) error { checks++; cancel(); return nil })
		if attempts == 1 {
			node.failLogs = false
		}
		return err
	}, time.Millisecond)
	if err != nil || attempts != 2 || checks != 1 {
		t.Fatalf("attempts=%d checks=%d err=%v", attempts, checks, err)
	}
}

func TestWatchQueueStopsOnReadinessFailure(t *testing.T) {
	store := scanStore(t, filepath.Join(t.TempDir(), "queue.db"))
	node := &scanNode{head: 1, logs: []types.Log{}}
	failure := errors.New("round not ready")
	calls := 0
	err := watchEvents(t.Context(), func(ctx context.Context) error {
		return pollQueue(ctx, node, store, betRPCLog().Address, func(context.Context) error { calls++; return failure })
	}, time.Millisecond)
	if !errors.Is(err, failure) || calls != 1 {
		t.Fatalf("checks=%d err=%v", calls, err)
	}
}

func TestWatchQueueRetriesChangedHeadAndReadConnectionFailure(t *testing.T) {
	for _, failure := range []error{rounds.ErrQueueChanged, casino.ErrReadRequest} {
		store := scanStore(t, filepath.Join(t.TempDir(), "queue.db"))
		node := &scanNode{head: 1, logs: []types.Log{}}
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		calls := 0
		err := watchEvents(ctx, func(ctx context.Context) error {
			return pollQueue(ctx, node, store, betRPCLog().Address, func(context.Context) error {
				calls++
				if calls == 1 {
					return fmt.Errorf("раунд 1: %w", failure)
				}
				cancel()
				return nil
			})
		}, time.Millisecond)
		cancel()
		if err != nil || calls != 2 {
			t.Fatalf("checks=%d err=%v", calls, err)
		}
	}
}

func TestWatchQueueCommandStopsOnMalformedNodeWithoutSending(t *testing.T) {
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("RPC_URL", emptyQueueRPC(t, true).URL)
	t.Setenv("DB_PATH", filepath.Join(t.TempDir(), "queue.db"))
	t.Setenv("CASINO_ADDRESS", betRPCLog().Address.Hex())
	t.Setenv("CROUPIER_PRIVATE_KEY", common.Bytes2Hex(crypto.FromECDSA(key)))
	if err := runCommand([]string{"watch-queue"}); err == nil || !strings.Contains(err.Error(), "узел не вернул список событий") {
		t.Fatalf("error=%v", err)
	}
}

func TestWatchQueueRejectsOtherNetworkBeforeCreatingDatabase(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			ID     json.RawMessage
			Method string
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		if request.Method != "eth_chainId" {
			t.Errorf("unexpected RPC %s", request.Method)
		}
		if err := json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": request.ID, "result": "0x1"}); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "queue.db")
	t.Setenv("RPC_URL", server.URL)
	t.Setenv("DB_PATH", path)
	t.Setenv("CASINO_ADDRESS", betRPCLog().Address.Hex())
	t.Setenv("CROUPIER_PRIVATE_KEY", common.Bytes2Hex(crypto.FromECDSA(key)))
	if err := runCommand([]string{"watch-queue"}); err == nil || !strings.Contains(err.Error(), "31337") {
		t.Fatalf("error=%v", err)
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("database touched: %v", err)
	}
}

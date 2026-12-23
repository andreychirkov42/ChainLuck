package main

import (
	"context"
	"errors"
	"math/big"
	"path/filepath"
	"testing"
	"time"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/core/types"
)

type failingEventNode struct {
	*scanNode
	method string
}

func (node failingEventNode) BlockNumber(ctx context.Context) (uint64, error) {
	if node.method == "head" {
		return 0, errors.New("private-token")
	}
	return node.scanNode.BlockNumber(ctx)
}
func (node failingEventNode) HeaderByNumber(ctx context.Context, block *big.Int) (*types.Header, error) {
	if node.method == "header" {
		return nil, errors.New("private-token")
	}
	return node.scanNode.HeaderByNumber(ctx, block)
}
func (node failingEventNode) FilterLogs(ctx context.Context, q ethereum.FilterQuery) ([]types.Log, error) {
	if node.method == "logs" {
		return nil, errors.New("private-token")
	}
	return node.scanNode.FilterLogs(ctx, q)
}
func TestSyncEventsMarksRPCFailuresForRetry(t *testing.T) {
	for _, method := range []string{"head", "header", "logs"} {
		t.Run(method, func(t *testing.T) {
			store := scanStore(t, filepath.Join(t.TempDir(), "events.db"))
			node := failingEventNode{scanNode: &scanNode{}, method: method}
			err := syncEvents(t.Context(), node, store, betRPCLog().Address)
			if !errors.Is(err, casino.ErrEventRequest) {
				t.Fatalf("error=%v", err)
			}
		})
	}
}
func TestWatchEventsDoesNotStartAfterCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := watchEvents(ctx, func(context.Context) error { t.Error("request after cancellation"); return nil }, time.Second); err != nil {
		t.Fatal(err)
	}
}
func TestWatchEventsReadsNewBlockAfterReachingTip(t *testing.T) {
	store := scanStore(t, filepath.Join(t.TempDir(), "events.db"))
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	node := &scanNode{logs: []types.Log{}}
	calls := 0
	attempt := func(ctx context.Context) error {
		calls++
		if calls == 3 {
			bet := betRPCLog()
			node.head = 3
			bet.BlockHash = scanHeader(3).Hash()
			node.logs = []types.Log{bet}
		}
		err := syncEvents(ctx, node, store, betRPCLog().Address)
		if err != nil {
			t.Error(err)
			cancel()
		}
		if calls == 3 {
			cancel()
		}
		return err
	}
	if err := watchEvents(ctx, attempt, time.Millisecond); err != nil {
		t.Fatal(err)
	}
	if calls != 3 || len(node.ranges) != 2 || node.ranges[1] != [2]uint64{1, 3} {
		t.Fatalf("calls=%d ranges=%v", calls, node.ranges)
	}
	events, err := store.Events(t.Context(), 0, 3)
	if err != nil || len(events) != 1 {
		t.Fatalf("events=%v err=%v", events, err)
	}
}

func TestWatchCommandUsesLoopAndStopsOnChainChange(t *testing.T) {
	store := scanStore(t, filepath.Join(t.TempDir(), "events.db"))
	zero := uint64(0)
	node := &scanNode{logs: []types.Log{}, changeBlock: &zero}
	err := processEventCommand(t.Context(), node, store, betRPCLog().Address, true)
	if err == nil || errors.Is(err, casino.ErrEventRequest) {
		t.Fatalf("error=%v", err)
	}
}

package casino

import (
	"context"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

func TestReadEventsRejectsMalformedLogsWithoutPartialResult(t *testing.T) {
	cases := []struct {
		name string
		log  types.Log
	}{
		{"wrong address", changedLog(roundLog(), func(log *types.Log) { log.Address = common.HexToAddress("0x9999") })},
		{"outside range", changedLog(roundLog(), func(log *types.Log) { log.BlockNumber = 10 })},
		{"removed", changedLog(roundLog(), func(log *types.Log) { log.Removed = true })},
		{"missing block hash", changedLog(roundLog(), func(log *types.Log) { log.BlockHash = common.Hash{} })},
		{"missing tx hash", changedLog(roundLog(), func(log *types.Log) { log.TxHash = common.Hash{} })},
		{"no topics", changedLog(roundLog(), func(log *types.Log) { log.Topics = nil })},
		{"unknown event", changedLog(roundLog(), func(log *types.Log) { log.Topics[0] = common.Hash{} })},
		{"zero round", changedLog(roundLog(), func(log *types.Log) { log.Topics[1] = common.Hash{} })},
		{"round extra topic", changedLog(roundLog(), func(log *types.Log) { log.Topics = append(log.Topics, common.Hash{}) })},
		{"round short data", changedLog(roundLog(), func(log *types.Log) { log.Data = log.Data[:31] })},
		{"round trailing data", changedLog(roundLog(), func(log *types.Log) { log.Data = append(log.Data, 0) })},
		{"zero commitment", changedLog(roundLog(), func(log *types.Log) { log.Data = make([]byte, 32) })},
		{"bet missing player", changedLog(betLog(), func(log *types.Log) { log.Topics = log.Topics[:2] })},
		{"bet short data", changedLog(betLog(), func(log *types.Log) { log.Data = log.Data[:95] })},
		{"bet trailing data", changedLog(betLog(), func(log *types.Log) { log.Data = append(log.Data, 0) })},
		{"zero player", changedLog(betLog(), func(log *types.Log) { log.Topics[2] = common.Hash{} })},
		{"player padding", changedLog(betLog(), func(log *types.Log) { log.Topics[2][0] = 1 })},
		{"zero amount", changedLog(betLog(), func(log *types.Log) { copy(log.Data[:32], make([]byte, 32)) })},
		{"zero deadline", changedLog(betLog(), func(log *types.Log) { copy(log.Data[64:], make([]byte, 32)) })},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			reader, err := NewEventReader(filterFunc(func(context.Context, ethereum.FilterQuery) ([]types.Log, error) {
				return []types.Log{roundLog(), tc.log}, nil
			}), roundLog().Address)
			if err != nil {
				t.Fatal(err)
			}
			if events, err := reader.Read(t.Context(), 8, 9); err == nil || events != nil {
				t.Fatalf("events=%v, error=%v; want no partial result", events, err)
			}
		})
	}
}

func changedLog(log types.Log, change func(*types.Log)) types.Log {
	change(&log)
	return log
}

func TestReadEventsRejectsDuplicateLogPositions(t *testing.T) {
	reader, err := NewEventReader(filterFunc(func(context.Context, ethereum.FilterQuery) ([]types.Log, error) {
		return []types.Log{roundLog(), roundLog()}, nil
	}), roundLog().Address)
	if err != nil {
		t.Fatal(err)
	}
	if events, err := reader.Read(t.Context(), 8, 9); err == nil || events != nil {
		t.Fatalf("duplicate result: %v, %v", events, err)
	}
}

func TestReadEventsPreservesLargeRoundIDAndAllowsZeroPlayerSeed(t *testing.T) {
	log := betLog()
	large := new(big.Int).Lsh(big.NewInt(1), 200)
	log.Topics[1] = common.BigToHash(large)
	copy(log.Data[32:64], make([]byte, 32))
	reader, err := NewEventReader(filterFunc(func(context.Context, ethereum.FilterQuery) ([]types.Log, error) {
		return []types.Log{log}, nil
	}), log.Address)
	if err != nil {
		t.Fatal(err)
	}
	events, err := reader.Read(t.Context(), 9, 9)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 1 || events[0].RoundID.Cmp(large) != 0 || events[0].PlayerSeed != (common.Hash{}) {
		t.Fatalf("unexpected event: %v", events)
	}
}

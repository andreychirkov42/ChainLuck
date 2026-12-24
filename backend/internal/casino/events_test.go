package casino

import (
	"context"
	"errors"
	"math/big"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

type filterFunc func(context.Context, ethereum.FilterQuery) ([]types.Log, error)

func (filter filterFunc) FilterLogs(ctx context.Context, query ethereum.FilterQuery) ([]types.Log, error) {
	return filter(ctx, query)
}

func roundLog() types.Log {
	return types.Log{
		Address: common.HexToAddress("0x1234"), BlockNumber: 8,
		BlockHash: common.HexToHash("0xa1"), TxHash: common.HexToHash("0xb1"), Index: 2,
		Topics: []common.Hash{crypto.Keccak256Hash([]byte("RoundOpened(uint256,bytes32)")), common.BigToHash(big.NewInt(7))},
		Data:   common.HexToHash("0xc1").Bytes(),
	}
}

func betLog() types.Log {
	amount := new(big.Int).Lsh(big.NewInt(1), 200)
	data := append(amount.FillBytes(make([]byte, 32)), common.HexToHash("0xd1").Bytes()...)
	data = append(data, common.LeftPadBytes(big.NewInt(1800000300).Bytes(), 32)...)
	data = append(data, make([]byte, 64)...)
	return types.Log{
		Address: common.HexToAddress("0x1234"), BlockNumber: 9,
		BlockHash: common.HexToHash("0xa2"), TxHash: common.HexToHash("0xb2"), Index: 0,
		Topics: []common.Hash{crypto.Keccak256Hash([]byte("BetPlaced(uint256,address,uint256,bytes32,uint256,uint8,uint8)")),
			common.BigToHash(big.NewInt(7)), common.HexToHash("0x5678")},
		Data: data,
	}
}

func TestReadEventsFiltersAddressRangeAndEventNames(t *testing.T) {
	opened, bet := roundLog(), betLog()
	client := filterFunc(func(_ context.Context, query ethereum.FilterQuery) ([]types.Log, error) {
		if query.FromBlock == nil || query.ToBlock == nil || query.FromBlock.Uint64() != 8 || query.ToBlock.Uint64() != 9 {
			t.Fatalf("unexpected range: %+v", query)
		}
		if !reflect.DeepEqual(query.Addresses, []common.Address{opened.Address}) || query.BlockHash != nil {
			t.Fatalf("unexpected address filter: %+v", query)
		}
		expected := []common.Hash{opened.Topics[0], bet.Topics[0]}
		for _, signature := range []string{"RoundSettled(uint256,address,bytes32,uint256,uint8,uint8)", "BetRefunded(uint256,address,uint256)", "Deposited(address,uint256)", "Withdrawn(address,uint256)", "Funded(address,uint256)"} {
			expected = append(expected, crypto.Keccak256Hash([]byte(signature)))
		}
		if !reflect.DeepEqual(query.Topics, [][]common.Hash{expected}) {
			t.Fatalf("unexpected event filter: %v", query.Topics)
		}
		return []types.Log{bet, opened}, nil
	})
	reader, err := NewEventReader(client, opened.Address)
	if err != nil {
		t.Fatal(err)
	}
	events, err := reader.Read(t.Context(), 8, 9)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[0].Name != "RoundOpened" || events[1].Name != "BetPlaced" {
		t.Fatalf("unexpected events: %+v", events)
	}
	if events[0].RoundID.Cmp(big.NewInt(7)) != 0 || events[0].Commitment != common.HexToHash("0xc1") {
		t.Fatalf("unexpected round: %+v", events[0])
	}
	if events[1].Amount.Cmp(new(big.Int).Lsh(big.NewInt(1), 200)) != 0 || events[1].Player != common.HexToAddress("0x5678") {
		t.Fatalf("unexpected bet: %+v", events[1])
	}
	if events[1].PlayerSeed != common.HexToHash("0xd1") || events[1].Deadline.Cmp(big.NewInt(1800000300)) != 0 {
		t.Fatal("bet seed or deadline was lost")
	}
	if events[1].BlockNumber != bet.BlockNumber || events[1].BlockHash != bet.BlockHash || events[1].TxHash != bet.TxHash || events[1].LogIndex != bet.Index {
		t.Fatal("event identity was lost")
	}
}

func TestReadEventsRejectsInvalidRangesBeforeRPC(t *testing.T) {
	client := filterFunc(func(context.Context, ethereum.FilterQuery) ([]types.Log, error) {
		t.Fatal("RPC called for invalid range")
		return nil, nil
	})
	reader, err := NewEventReader(client, roundLog().Address)
	if err != nil {
		t.Fatal(err)
	}
	for _, bounds := range [][2]uint64{{9, 8}, {0, 1000}, {0, ^uint64(0)}} {
		if _, err := reader.Read(t.Context(), bounds[0], bounds[1]); err == nil {
			t.Fatalf("accepted range %v", bounds)
		}
	}
}

func TestReadEventsAllowsEmptyAndBoundaryRanges(t *testing.T) {
	reader, err := NewEventReader(filterFunc(func(context.Context, ethereum.FilterQuery) ([]types.Log, error) {
		return []types.Log{}, nil
	}), roundLog().Address)
	if err != nil {
		t.Fatal(err)
	}
	for _, bounds := range [][2]uint64{{0, 0}, {0, 999}, {^uint64(0), ^uint64(0)}} {
		if events, err := reader.Read(t.Context(), bounds[0], bounds[1]); err != nil || len(events) != 0 {
			t.Fatalf("range %v: events=%v, error=%v", bounds, events, err)
		}
	}
}

func TestReadEventsHidesRPCDetailsAndHonorsCancellation(t *testing.T) {
	client := filterFunc(func(ctx context.Context, _ ethereum.FilterQuery) ([]types.Log, error) {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, &url.Error{Op: "Post", URL: "https://node/private-token", Err: errors.New("failed")}
	})
	reader, err := NewEventReader(client, roundLog().Address)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := reader.Read(t.Context(), 8, 9); err == nil || strings.Contains(err.Error(), "private-token") {
		t.Fatalf("unsafe RPC error: %v", err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := reader.Read(ctx, 8, 9); !errors.Is(err, context.Canceled) {
		t.Fatalf("error=%v, want cancellation", err)
	}
}

func TestNewEventReaderRejectsMissingClientOrAddress(t *testing.T) {
	if _, err := NewEventReader(nil, roundLog().Address); err == nil {
		t.Fatal("accepted nil client")
	}
	if _, err := NewEventReader(filterFunc(nil), common.Address{}); err == nil {
		t.Fatal("accepted zero address")
	}
}

package casino

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"sort"
	"strings"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

const MaxEventBlocks uint64 = 1000

var ErrEventRequest = errors.New("ошибка запроса к узлу")

type LogFilterer interface {
	FilterLogs(context.Context, ethereum.FilterQuery) ([]types.Log, error)
}

type EventReader struct {
	client  LogFilterer
	address common.Address
	abi     abi.ABI
}

type Event struct {
	Name        string
	RoundID     *big.Int
	Commitment  common.Hash
	Player      common.Address
	Amount      *big.Int
	PlayerSeed  common.Hash
	Deadline    *big.Int
	BlockNumber uint64
	BlockHash   common.Hash
	TxHash      common.Hash
	LogIndex    uint
	Game        uint8
	Choice      uint8
	Result      uint8
	Secret      common.Hash
	Payout      *big.Int
}

func NewEventReader(client LogFilterer, address common.Address) (EventReader, error) {
	if client == nil || address == (common.Address{}) {
		return EventReader{}, errors.New("для чтения событий нужны клиент и ненулевой адрес казино")
	}
	contract, err := abi.JSON(strings.NewReader(contractABI))
	if err != nil {
		return EventReader{}, fmt.Errorf("чтение интерфейса казино: %w", err)
	}
	return EventReader{client: client, address: address, abi: contract}, nil
}

func (reader EventReader) Read(ctx context.Context, from, to uint64) ([]Event, error) {
	if from > to || to-from >= MaxEventBlocks {
		return nil, fmt.Errorf("нужен диапазон от 1 до %d блоков", MaxEventBlocks)
	}
	query := ethereum.FilterQuery{
		FromBlock: new(big.Int).SetUint64(from), ToBlock: new(big.Int).SetUint64(to),
		Addresses: []common.Address{reader.address},
		Topics:    [][]common.Hash{reader.eventTopics()},
	}
	logs, err := reader.client.FilterLogs(ctx, query)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("чтение событий: %w", ErrEventRequest)
	}
	if logs == nil {
		return nil, errors.New("узел не вернул список событий")
	}
	events := make([]Event, 0, len(logs))
	for _, log := range logs {
		if log.BlockNumber < from || log.BlockNumber > to {
			return nil, errors.New("событие за пределами запрошенных блоков")
		}
		event, err := reader.decode(log)
		if err != nil {
			return nil, fmt.Errorf("событие в блоке %d, позиция %d: %w", log.BlockNumber, log.Index, err)
		}
		events = append(events, event)
	}
	sort.Slice(events, func(i, j int) bool {
		if events[i].BlockNumber == events[j].BlockNumber {
			return events[i].LogIndex < events[j].LogIndex
		}
		return events[i].BlockNumber < events[j].BlockNumber
	})
	for i := 1; i < len(events); i++ {
		if events[i].BlockNumber == events[i-1].BlockNumber && events[i].LogIndex == events[i-1].LogIndex {
			return nil, errors.New("узел вернул повторную позицию события")
		}
	}
	return events, nil
}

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
		Topics:    [][]common.Hash{{reader.abi.Events["RoundOpened"].ID, reader.abi.Events["BetPlaced"].ID}},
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

func (reader EventReader) decode(log types.Log) (Event, error) {
	if log.Address != reader.address || log.Removed || log.BlockHash == (common.Hash{}) || log.TxHash == (common.Hash{}) {
		return Event{}, errors.New("неверный адрес или состояние записи события")
	}
	if len(log.Topics) < 2 {
		return Event{}, errors.New("в событии отсутствует номер раунда")
	}
	roundID := new(big.Int).SetBytes(log.Topics[1][:])
	if roundID.Sign() == 0 {
		return Event{}, errors.New("нулевой номер раунда")
	}
	event := Event{RoundID: roundID, BlockNumber: log.BlockNumber, BlockHash: log.BlockHash,
		TxHash: log.TxHash, LogIndex: log.Index}
	switch log.Topics[0] {
	case reader.abi.Events["RoundOpened"].ID:
		return reader.decodeRound(event, log)
	case reader.abi.Events["BetPlaced"].ID:
		return reader.decodeBet(event, log)
	default:
		return Event{}, errors.New("неизвестное событие казино")
	}
}

func (reader EventReader) decodeRound(event Event, log types.Log) (Event, error) {
	if len(log.Topics) != 2 || len(log.Data) != abiWordSize {
		return Event{}, errors.New("неверный размер RoundOpened")
	}
	var data struct{ Commitment [32]byte }
	if err := reader.abi.UnpackIntoInterface(&data, "RoundOpened", log.Data); err != nil {
		return Event{}, errors.New("неверные данные RoundOpened")
	}
	if data.Commitment == ([32]byte{}) {
		return Event{}, errors.New("пустой хеш в RoundOpened")
	}
	event.Name, event.Commitment = "RoundOpened", data.Commitment
	return event, nil
}

func (reader EventReader) decodeBet(event Event, log types.Log) (Event, error) {
	const betDataWords = 3
	if len(log.Topics) != 3 || len(log.Data) != betDataWords*abiWordSize {
		return Event{}, errors.New("неверный размер BetPlaced")
	}
	playerWord := new(big.Int).SetBytes(log.Topics[2][:])
	if playerWord.Sign() == 0 || playerWord.BitLen() > common.AddressLength*8 {
		return Event{}, errors.New("неверный адрес игрока в BetPlaced")
	}
	var data struct {
		Amount     *big.Int
		PlayerSeed [32]byte
		Deadline   *big.Int
	}
	if err := reader.abi.UnpackIntoInterface(&data, "BetPlaced", log.Data); err != nil {
		return Event{}, errors.New("неверные данные BetPlaced")
	}
	if data.Amount.Sign() <= 0 || data.Deadline.Sign() <= 0 {
		return Event{}, errors.New("нулевая сумма или срок в BetPlaced")
	}
	event.Name, event.Player = "BetPlaced", common.BigToAddress(playerWord)
	event.Amount, event.PlayerSeed, event.Deadline = data.Amount, data.PlayerSeed, data.Deadline
	return event, nil
}

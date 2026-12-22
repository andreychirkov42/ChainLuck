package storage

import (
	"errors"
	"math"
	"math/big"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/ethereum/go-ethereum/common"
)

const uint256Bits = 256

func validateEventRange(from, to uint64) error {
	if from > to || to > math.MaxInt64 || to-from >= casino.MaxEventBlocks {
		return errors.New("нужен диапазон до 1000 блоков в пределах int64")
	}
	return nil
}

func validateEventBatch(batch EventBatch) error {
	if err := validateEventRange(batch.From, batch.To); err != nil {
		return err
	}
	if batch.Genesis == (common.Hash{}) || batch.Address == (common.Address{}) || batch.BlockHash == (common.Hash{}) || batch.Events == nil {
		return errors.New("для сохранения нужны сеть, контракт, хеш блока и результат чтения событий")
	}
	if batch.To == 0 && batch.BlockHash != batch.Genesis {
		return errors.New("блок 0 не совпадает с первым блоком сети")
	}
	for i, event := range batch.Events {
		if err := validateStoredEvent(event); err != nil {
			return err
		}
		if event.BlockNumber < batch.From || event.BlockNumber > batch.To ||
			event.BlockNumber == batch.To && event.BlockHash != batch.BlockHash ||
			event.BlockNumber == 0 && event.BlockHash != batch.Genesis {
			return errors.New("событие не соответствует диапазону или хешу блока")
		}
		if i > 0 {
			previous := batch.Events[i-1]
			if event.BlockNumber < previous.BlockNumber || event.BlockNumber == previous.BlockNumber &&
				(event.LogIndex <= previous.LogIndex || event.BlockHash != previous.BlockHash) {
				return errors.New("события должны идти по порядку без повторов и смены хеша одного блока")
			}
		}
	}
	return nil
}

func validateStoredEvent(event casino.Event) error {
	if !isUint256(event.RoundID) || event.BlockNumber > math.MaxInt64 || uint64(event.LogIndex) > math.MaxInt64 ||
		event.BlockHash == (common.Hash{}) || event.TxHash == (common.Hash{}) {
		return errors.New("неверные номер раунда или положение события")
	}
	switch event.Name {
	case "RoundOpened":
		if event.Commitment == (common.Hash{}) {
			return errors.New("в событии открытия раунда отсутствует хеш секрета")
		}
	case "BetPlaced":
		if event.Player == (common.Address{}) || !isUint256(event.Amount) || !isUint256(event.Deadline) {
			return errors.New("в событии ставки неверны игрок, сумма или срок")
		}
	default:
		return errors.New("неизвестное событие казино")
	}
	return nil
}

func isUint256(value *big.Int) bool {
	return value != nil && value.Sign() > 0 && value.BitLen() <= uint256Bits
}

package casino

import (
	"errors"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
)

func validEventNumber(value *big.Int, canBeZero bool) bool {
	return value != nil && value.BitLen() <= roundIDBits && (value.Sign() > 0 || canBeZero && value.Sign() == 0)
}

func ValidateEvent(event Event) error {
	if event.BlockHash == (common.Hash{}) || event.TxHash == (common.Hash{}) {
		return errors.New("у события отсутствует положение в цепочке")
	}
	if event.Name == "RoundOpened" || event.Name == "BetPlaced" || event.Name == "RoundSettled" || event.Name == "BetRefunded" {
		if !validEventNumber(event.RoundID, false) {
			return errors.New("неверный номер раунда события")
		}
	} else if event.RoundID != nil {
		return errors.New("у движения средств указан номер раунда")
	}
	if event.Name != "RoundOpened" && event.Player == (common.Address{}) {
		return errors.New("в событии отсутствует участник")
	}
	switch event.Name {
	case "RoundOpened":
		if event.Commitment == (common.Hash{}) {
			return errors.New("в событии открытия раунда отсутствует хеш секрета")
		}
	case "BetPlaced":
		if !validEventNumber(event.Amount, false) || !validEventNumber(event.Deadline, false) || !ValidGameChoice(event.Game, event.Choice) {
			return errors.New("неверная сумма, срок или игра ставки")
		}
	case "RoundSettled":
		if !validEventNumber(event.Payout, true) || !ValidGameChoice(event.Game, event.Result) {
			return errors.New("неверная выплата или результат раунда")
		}
	case "BetRefunded", "Deposited", "Withdrawn", "Funded":
		if !validEventNumber(event.Amount, false) {
			return errors.New("неверная сумма движения средств")
		}
	default:
		return errors.New("неизвестное событие казино")
	}
	return nil
}

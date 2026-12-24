package casino

import (
	"errors"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

func (reader EventReader) eventTopics() []common.Hash {
	names := []string{"RoundOpened", "BetPlaced", "RoundSettled", "BetRefunded", "Deposited", "Withdrawn", "Funded"}
	topics := make([]common.Hash, 0, len(names))
	for _, name := range names {
		topics = append(topics, reader.abi.Events[name].ID)
	}
	return topics
}

func (reader EventReader) eventName(topic common.Hash) string {
	for name, event := range reader.abi.Events {
		if event.ID == topic {
			return name
		}
	}
	return ""
}

func (reader EventReader) decode(log types.Log) (Event, error) {
	if log.Address != reader.address || log.Removed || log.BlockHash == (common.Hash{}) || log.TxHash == (common.Hash{}) || len(log.Topics) == 0 {
		return Event{}, errors.New("неверный адрес или состояние записи события")
	}
	name := reader.eventName(log.Topics[0])
	definition, ok := reader.abi.Events[name]
	if !ok {
		return Event{}, errors.New("неизвестное событие казино")
	}
	indexed := len(definition.Inputs) - len(definition.Inputs.NonIndexed())
	if len(log.Topics) != indexed+1 || len(log.Data) != abiWordSize*len(definition.Inputs.NonIndexed()) {
		return Event{}, errors.New("неверный размер события " + name)
	}
	event := Event{Name: name, BlockNumber: log.BlockNumber, BlockHash: log.BlockHash, TxHash: log.TxHash, LogIndex: log.Index}
	playerTopic := 1
	if name == "RoundOpened" || name == "BetPlaced" || name == "RoundSettled" || name == "BetRefunded" {
		event.RoundID = new(big.Int).SetBytes(log.Topics[1][:])
		playerTopic = 2
	}
	if name != "RoundOpened" {
		player := new(big.Int).SetBytes(log.Topics[playerTopic][:])
		if player.Sign() == 0 || player.BitLen() > common.AddressLength*8 {
			return Event{}, errors.New("неверный адрес участника события")
		}
		event.Player = common.BigToAddress(player)
	}
	event, err := reader.decodeData(event, log.Data)
	if err != nil {
		return Event{}, err
	}
	if err := ValidateEvent(event); err != nil {
		return Event{}, err
	}
	return event, nil
}

func (reader EventReader) decodeData(event Event, raw []byte) (Event, error) {
	switch event.Name {
	case "RoundOpened":
		var data struct{ Commitment [32]byte }
		if err := reader.abi.UnpackIntoInterface(&data, event.Name, raw); err != nil {
			return Event{}, errors.New("неверные данные RoundOpened")
		}
		event.Commitment = data.Commitment
		return event, nil
	case "BetPlaced":
		return reader.decodeBet(event, raw)
	case "RoundSettled":
		return reader.decodeSettlement(event, raw)
	default:
		var data struct{ Amount *big.Int }
		if err := reader.abi.UnpackIntoInterface(&data, event.Name, raw); err != nil {
			return Event{}, errors.New("неверные данные движения средств")
		}
		event.Amount = data.Amount
		return event, nil
	}
}

func (reader EventReader) decodeBet(event Event, raw []byte) (Event, error) {
	var data struct {
		Amount     *big.Int
		PlayerSeed [32]byte
		Deadline   *big.Int
		Game       uint8
		Choice     uint8
	}
	if err := reader.abi.UnpackIntoInterface(&data, event.Name, raw); err != nil {
		return Event{}, errors.New("неверные данные BetPlaced")
	}
	event.Amount, event.PlayerSeed, event.Deadline = data.Amount, data.PlayerSeed, data.Deadline
	event.Game, event.Choice = data.Game, data.Choice
	return event, nil
}

func (reader EventReader) decodeSettlement(event Event, raw []byte) (Event, error) {
	var data struct {
		Secret [32]byte
		Payout *big.Int
		Game   uint8
		Result uint8
	}
	if err := reader.abi.UnpackIntoInterface(&data, event.Name, raw); err != nil {
		return Event{}, errors.New("неверные данные RoundSettled")
	}
	event.Secret, event.Payout, event.Game, event.Result = data.Secret, data.Payout, data.Game, data.Result
	return event, nil
}

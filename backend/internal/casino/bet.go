package casino

import (
	"context"
	"errors"
	"math/big"

	"github.com/ethereum/go-ethereum/common"
)

const (
	BetNone uint8 = iota
	BetActive
	BetSettled
	BetRefunded
)
const roundIDBits = 256

type BetState struct {
	Commitment common.Hash
	Player     common.Address
	Amount     *big.Int
	PlayerSeed [32]byte
	Deadline   *big.Int
	Status     uint8
	Game       uint8
	Choice     uint8
}

func (casino Casino) Bet(ctx context.Context, roundID, block *big.Int) (BetState, error) {
	if roundID == nil || roundID.Sign() <= 0 || roundID.BitLen() > roundIDBits || block == nil || block.Sign() < 0 {
		return BetState{}, errors.New("нужны положительный номер раунда uint256 и неотрицательный номер блока")
	}
	at := new(big.Int).Set(block)
	round := new(big.Int).Set(roundID)
	commitment, err := casino.call(ctx, "commitments", at, round)
	if err != nil {
		return BetState{}, err
	}
	hash, ok := commitment[0].([32]byte)
	if !ok || hash == ([32]byte{}) {
		return BetState{}, errors.New("раунд не существует или контракт вернул пустой хеш")
	}
	values, err := casino.call(ctx, "bets", at, round)
	if err != nil {
		return BetState{}, err
	}
	var bet BetState
	if err := casino.abi.Methods["bets"].Outputs.Copy(&bet, values); err != nil {
		return BetState{}, errors.New("неверные поля ставки в ответе контракта")
	}
	bet.Commitment = hash
	if err := validateBet(bet); err != nil {
		return BetState{}, err
	}
	return bet, nil
}
func validateBet(bet BetState) error {
	if bet.Amount == nil || bet.Deadline == nil || bet.Status > BetRefunded {
		return errors.New("контракт вернул неверное состояние ставки")
	}
	if bet.Status == BetNone {
		if bet.Player != (common.Address{}) || bet.Amount.Sign() != 0 || bet.Deadline.Sign() != 0 || bet.PlayerSeed != ([32]byte{}) || bet.Game != 0 || bet.Choice != 0 {
			return errors.New("у отсутствующей ставки заполнены поля")
		}
		return nil
	}
	if bet.Player == (common.Address{}) || bet.Amount.Sign() <= 0 || bet.Deadline.Sign() <= 0 || !ValidGameChoice(bet.Game, bet.Choice) {
		return errors.New("у ставки отсутствуют игрок, сумма или срок")
	}
	return nil
}

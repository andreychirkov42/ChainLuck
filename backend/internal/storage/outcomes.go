package storage

import (
	"context"
	"errors"
	"fmt"
	"math/big"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

type BetOutcome struct {
	Status             string
	Payout             *big.Int
	Refund             *big.Int
	Result             *uint8
	Secret             *common.Hash
	Commitment         common.Hash
	CommitmentVerified bool
	TxHash             common.Hash
}

func (store *Store) snapshotEvents(ctx context.Context, through uint64) ([]casino.Event, error) {
	cursor, err := store.EventCursor(ctx)
	if err != nil {
		return nil, err
	}
	if through > cursor.BlockNumber {
		return nil, ErrHistoryBlock
	}
	rows, err := store.db.QueryContext(ctx, "SELECT block_number, log_index, payload FROM casino_events WHERE block_number <= ? ORDER BY block_number, log_index", through)
	if err != nil {
		return nil, fmt.Errorf("чтение снимка событий: %w", err)
	}
	return collectEvents(rows, nil)
}

func (store *Store) betOutcomes(ctx context.Context, through uint64, bets []casino.Event) (map[string]BetOutcome, error) {
	wanted := make(map[string]casino.Event, len(bets))
	for _, bet := range bets {
		wanted[bet.RoundID.String()] = bet
	}
	result := make(map[string]BetOutcome, len(bets))
	if len(bets) == 0 {
		return result, nil
	}
	events, err := store.snapshotEvents(ctx, through)
	if err != nil {
		return nil, err
	}
	openings := make(map[string]common.Hash)
	for _, event := range events {
		if event.RoundID == nil {
			continue
		}
		id := event.RoundID.String()
		if _, ok := wanted[id]; !ok {
			continue
		}
		if event.Name == "RoundOpened" {
			if _, ok := openings[id]; ok {
				return nil, errors.New("повторное открытие раунда в истории")
			}
			openings[id] = event.Commitment
		}
		if event.Name != "RoundSettled" && event.Name != "BetRefunded" {
			continue
		}
		if _, ok := result[id]; ok {
			return nil, errors.New("повторное завершение раунда в истории")
		}
		outcome, err := verifiedOutcome(wanted[id], event, openings[id])
		if err != nil {
			return nil, err
		}
		result[id] = outcome
	}
	return result, nil
}

func verifiedOutcome(bet, event casino.Event, commitment common.Hash) (BetOutcome, error) {
	if bet.Player != event.Player || event.BlockNumber < bet.BlockNumber || event.BlockNumber == bet.BlockNumber && event.LogIndex <= bet.LogIndex {
		return BetOutcome{}, errors.New("завершение не соответствует ставке")
	}
	result := BetOutcome{TxHash: event.TxHash, Commitment: commitment}
	if event.Name == "BetRefunded" {
		if event.Amount == nil || event.Amount.Cmp(bet.Amount) != 0 {
			return BetOutcome{}, errors.New("сумма возврата не соответствует ставке")
		}
		result.Status, result.Refund = "refunded", new(big.Int).Set(event.Amount)
		return result, nil
	}
	if event.Payout == nil || event.Game != bet.Game || commitment == (common.Hash{}) || crypto.Keccak256Hash(event.Secret[:]) != commitment {
		return BetOutcome{}, errors.New("публичное раскрытие не соответствует раунду")
	}
	if event.Payout.Cmp(expectedPayout(bet, event.Result)) != 0 {
		return BetOutcome{}, errors.New("начисление не соответствует результату ставки")
	}
	result.Status, result.Payout = "settled", new(big.Int).Set(event.Payout)
	secret, choice := event.Secret, event.Result
	result.Secret, result.Result, result.CommitmentVerified = &secret, &choice, true
	return result, nil
}

func expectedPayout(bet casino.Event, result uint8) *big.Int {
	if bet.Choice != result {
		return new(big.Int)
	}
	const regularMultiplier = 2
	const zeroMultiplier = 36
	const exactSevenMultiplier = 5
	const zeroChoice = 4
	const exactSevenChoice = 7
	multiplier := int64(regularMultiplier)
	if bet.Choice == zeroChoice {
		multiplier = zeroMultiplier
	}
	if bet.Choice == exactSevenChoice {
		multiplier = exactSevenMultiplier
	}
	return new(big.Int).Mul(bet.Amount, big.NewInt(multiplier))
}

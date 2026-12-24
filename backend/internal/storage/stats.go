package storage

import (
	"context"
	"errors"
	"math/big"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/ethereum/go-ethereum/common"
)

type StatsQuery struct {
	Through uint64
	Player  common.Address
}
type Statistics struct {
	Bets, Settled, Wins, Refunded, OpenRounds, Unsettled         uint64
	Turnover, Payouts, Refunds, Deposited, Withdrawn, BankFunded *big.Int
}

func emptyStatistics() Statistics {
	return Statistics{Turnover: new(big.Int), Payouts: new(big.Int), Refunds: new(big.Int), Deposited: new(big.Int), Withdrawn: new(big.Int), BankFunded: new(big.Int)}
}

func (store *Store) Statistics(ctx context.Context, query StatsQuery) (Statistics, error) {
	events, err := store.snapshotEvents(ctx, query.Through)
	if err != nil {
		return Statistics{}, err
	}
	stats := emptyStatistics()
	bets := make(map[string]casino.Event)
	openings := make(map[string]common.Hash)
	completed := make(map[string]bool)
	for _, event := range events {
		if event.Name == "RoundOpened" {
			id := event.RoundID.String()
			if _, ok := openings[id]; ok {
				return Statistics{}, errors.New("повторное открытие раунда")
			}
			openings[id] = event.Commitment
		}
		if event.Name == "BetPlaced" {
			id := event.RoundID.String()
			if _, ok := bets[id]; ok {
				return Statistics{}, errors.New("повторная ставка в раунде")
			}
			bets[id] = event
		}
		if event.Name == "RoundSettled" || event.Name == "BetRefunded" {
			id := event.RoundID.String()
			bet, ok := bets[id]
			if !ok || completed[id] {
				return Statistics{}, errors.New("неверное завершение ставки")
			}
			if _, err := verifiedOutcome(bet, event, openings[id]); err != nil {
				return Statistics{}, err
			}
			completed[id] = true
		}
		if query.Player != (common.Address{}) && event.Player != query.Player {
			continue
		}
		addStatistics(&stats, event)
	}
	for id := range openings {
		if _, ok := bets[id]; !ok && query.Player == (common.Address{}) {
			stats.OpenRounds++
		}
	}
	stats.Unsettled = stats.Bets - stats.Settled - stats.Refunded
	return stats, nil
}

func addStatistics(stats *Statistics, event casino.Event) {
	switch event.Name {
	case "BetPlaced":
		stats.Bets++
		stats.Turnover.Add(stats.Turnover, event.Amount)
	case "RoundSettled":
		stats.Settled++
		stats.Payouts.Add(stats.Payouts, event.Payout)
		if event.Payout.Sign() > 0 {
			stats.Wins++
		}
	case "BetRefunded":
		stats.Refunded++
		stats.Refunds.Add(stats.Refunds, event.Amount)
	case "Deposited":
		stats.Deposited.Add(stats.Deposited, event.Amount)
	case "Withdrawn":
		stats.Withdrawn.Add(stats.Withdrawn, event.Amount)
	case "Funded":
		stats.BankFunded.Add(stats.BankFunded, event.Amount)
	}
}

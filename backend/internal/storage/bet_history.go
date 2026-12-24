package storage

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/ethereum/go-ethereum/common"
)

const MaxBetLimit = 100
const MaxBetOffset = 10000

var ErrHistoryBlock = errors.New("номер блока истории ещё не сохранён")

type BetQuery struct {
	Player  common.Address
	Limit   int
	Offset  int
	Through uint64
}
type BetPage struct {
	Bets      []casino.Event
	HasMore   bool
	Truncated bool
	Outcomes  map[string]BetOutcome
}

func (store *Store) BetHistory(ctx context.Context, query BetQuery) (BetPage, error) {
	if query.Player == (common.Address{}) || query.Limit < 1 || query.Limit > MaxBetLimit || query.Offset < 0 || query.Offset > MaxBetOffset {
		return BetPage{}, errors.New("неверные параметры истории ставок")
	}
	cursor, err := store.EventCursor(ctx)
	if err != nil {
		return BetPage{}, err
	}
	if query.Through > cursor.BlockNumber {
		return BetPage{}, ErrHistoryBlock
	}
	rows, err := store.db.QueryContext(ctx, `SELECT block_number, log_index, payload FROM casino_events
  WHERE block_number <= ? AND json_extract(payload,'$.Name') = 'BetPlaced'
  AND lower(json_extract(payload,'$.Player')) = ?
  ORDER BY block_number DESC, log_index DESC LIMIT ? OFFSET ?`,
		query.Through, strings.ToLower(query.Player.Hex()), query.Limit+1, query.Offset)
	if err != nil {
		return BetPage{}, fmt.Errorf("чтение истории ставок: %w", err)
	}
	events, err := collectEvents(rows, nil)
	if err != nil {
		return BetPage{}, err
	}
	page := BetPage{Bets: events, HasMore: len(events) > query.Limit}
	if page.HasMore {
		page.Bets = events[:query.Limit]
		if query.Offset > MaxBetOffset-query.Limit {
			page.HasMore = false
			page.Truncated = true
		}
	}
	page.Outcomes, err = store.betOutcomes(ctx, query.Through, page.Bets)
	if err != nil {
		return BetPage{}, err
	}
	return page, nil
}

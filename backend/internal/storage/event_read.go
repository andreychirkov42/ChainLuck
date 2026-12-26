package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"slices"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/ethereum/go-ethereum/common"
)

func (store *Store) Events(ctx context.Context, from, to uint64) ([]casino.Event, error) {
	if err := validateEventRange(from, to); err != nil {
		return nil, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT block_number, log_index, payload FROM casino_events
		WHERE block_number BETWEEN ? AND ? ORDER BY block_number, log_index`, from, to)
	if err != nil {
		return nil, fmt.Errorf("чтение сохранённых событий: %w", err)
	}
	return collectEvents(rows, nil)
}

func (store *Store) BetCandidates(ctx context.Context, through, timestamp uint64) ([]casino.Event, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT block_number, log_index, payload FROM casino_events
		WHERE block_number <= ? ORDER BY block_number, log_index`, through)
	if err != nil {
		return nil, fmt.Errorf("чтение ставок: %w", err)
	}
	cutoff := new(big.Int).SetUint64(timestamp)
	finished := make(map[common.Hash]bool)
	bets, err := collectEvents(rows, func(event casino.Event) bool {
		if event.Name == "RoundSettled" || event.Name == "BetRefunded" {
			finished[common.BigToHash(event.RoundID)] = true
		}
		return event.Name == "BetPlaced" && event.Deadline.Cmp(cutoff) >= 0
	})
	if err != nil {
		return nil, err
	}
	return slices.DeleteFunc(bets, func(event casino.Event) bool {
		return finished[common.BigToHash(event.RoundID)]
	}), nil
}

func collectEvents(rows *sql.Rows, keep func(casino.Event) bool) ([]casino.Event, error) {
	events, readErr := readStoredEvents(rows, keep)
	if closeErr := rows.Close(); closeErr != nil {
		return nil, errors.Join(readErr, fmt.Errorf("закрытие списка событий: %w", closeErr))
	}
	return events, readErr
}

func readStoredEvents(rows *sql.Rows, keep func(casino.Event) bool) ([]casino.Event, error) {
	events := make([]casino.Event, 0)
	for rows.Next() {
		var block, index int64
		var payload string
		if err := rows.Scan(&block, &index, &payload); err != nil {
			return nil, fmt.Errorf("чтение записи события: %w", err)
		}
		var event casino.Event
		if err := json.Unmarshal([]byte(payload), &event); err != nil {
			return nil, errors.New("повреждены данные сохранённого события")
		}
		if block < 0 || index < 0 || event.BlockNumber != uint64(block) || uint64(event.LogIndex) != uint64(index) {
			return nil, errors.New("позиция события не совпадает с записью в базе")
		}
		if err := validateStoredEvent(event); err != nil {
			return nil, err
		}
		if keep == nil || keep(event) {
			events = append(events, event)
		}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("обход сохранённых событий: %w", err)
	}
	return events, nil
}

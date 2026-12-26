package storage

import (
	"context"
	"errors"
	"fmt"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/ethereum/go-ethereum/common"
)

type RoundPool struct {
	Available []casino.Event
	Pending   []common.Hash
	Reveals   []casino.Event
}

func (store *Store) RoundPool(ctx context.Context) (RoundPool, error) {
	cursor, err := store.EventCursor(ctx)
	if err != nil {
		return RoundPool{}, err
	}
	rows, err := store.db.QueryContext(ctx, `SELECT block_number,log_index,payload FROM casino_events
 WHERE block_number<=? ORDER BY block_number,log_index`, cursor.BlockNumber)
	if err != nil {
		return RoundPool{}, fmt.Errorf("чтение пула раундов: %w", err)
	}
	events, err := collectEvents(rows, nil)
	if err != nil {
		return RoundPool{}, err
	}
	opened := make(map[common.Hash]bool)
	busy := make(map[common.Hash]bool)
	for _, event := range events {
		switch event.Name {
		case "RoundOpened":
			opened[event.Commitment] = true
		case "BetPlaced":
			busy[common.BigToHash(event.RoundID)] = true
		}
	}
	pool := RoundPool{Available: make([]casino.Event, 0), Pending: make([]common.Hash, 0)}
	seen := make(map[common.Hash]bool)
	for _, event := range events {
		if event.Name != "RoundOpened" || busy[common.BigToHash(event.RoundID)] {
			continue
		}
		if seen[event.Commitment] {
			return RoundPool{}, errors.New("повторный хеш в пуле раундов")
		}
		seen[event.Commitment] = true
		pool.Available = append(pool.Available, event)
	}
	records, err := store.openingHashes(ctx)
	if err != nil {
		return RoundPool{}, err
	}
	for _, hash := range records {
		if !opened[hash] {
			pool.Pending = append(pool.Pending, hash)
		}
	}
	if err := store.poolReveals(ctx, events, &pool); err != nil {
		return RoundPool{}, err
	}
	return pool, nil
}

func (store *Store) poolReveals(ctx context.Context, events []casino.Event, pool *RoundPool) error {
	rows, err := store.db.QueryContext(ctx, `SELECT commitment FROM reveals
 WHERE commitment NOT IN (SELECT commitment FROM checked_reveals) ORDER BY length(nonce),nonce`)
	if err != nil {
		return fmt.Errorf("чтение журнала раскрытий: %w", err)
	}
	hashes, readErr := readHashes(rows)
	if err := errors.Join(readErr, rows.Close()); err != nil {
		return err
	}
	if len(hashes) == 0 {
		return nil
	}
	opened := make(map[common.Hash]casino.Event)
	for _, event := range events {
		if event.Name == "RoundOpened" {
			opened[event.Commitment] = event
		}
	}
	pool.Reveals = make([]casino.Event, 0, len(hashes))
	for _, hash := range hashes {
		event, ok := opened[hash]
		if !ok {
			return errors.New("раунд из журнала раскрытий отсутствует в событиях")
		}
		pool.Reveals = append(pool.Reveals, event)
	}
	return nil
}

func (store *Store) openingHashes(ctx context.Context) ([]common.Hash, error) {
	rows, err := store.db.QueryContext(ctx, "SELECT commitment FROM open_rounds ORDER BY length(nonce),nonce")
	if err != nil {
		return nil, fmt.Errorf("чтение незавершённых открытий: %w", err)
	}
	hashes, readErr := readHashes(rows)
	return hashes, errors.Join(readErr, rows.Close())
}

package storage

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/ethereum/go-ethereum/common"
)

const eventSchema = `CREATE TABLE IF NOT EXISTS event_scan (
	id INTEGER PRIMARY KEY CHECK(id = 1),
	genesis BLOB NOT NULL CHECK(length(genesis) = 32),
	address BLOB NOT NULL CHECK(length(address) = 20),
	last_block INTEGER NOT NULL CHECK(last_block >= 0),
	block_hash BLOB NOT NULL CHECK(length(block_hash) = 32)
) STRICT;
CREATE TABLE IF NOT EXISTS casino_events (
	block_number INTEGER NOT NULL CHECK(block_number >= 0),
	log_index INTEGER NOT NULL CHECK(log_index >= 0),
	payload TEXT NOT NULL,
	PRIMARY KEY(block_number, log_index)
) STRICT;`

type EventBatch struct {
	Genesis           common.Hash
	Address           common.Address
	From              uint64
	To                uint64
	PreviousBlockHash common.Hash
	BlockHash         common.Hash
	Events            []casino.Event
}

type EventCursor struct {
	Genesis     common.Hash
	Address     common.Address
	BlockNumber uint64
	BlockHash   common.Hash
}

func (store *Store) SaveEventBatch(ctx context.Context, batch EventBatch) error {
	if err := validateEventBatch(batch); err != nil {
		return err
	}
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("начало сохранения событий: %w", err)
	}
	cursor, readErr := readEventCursor(ctx, tx)
	if err := checkEventPosition(cursor, readErr, batch); err != nil {
		return rollback(tx, err)
	}
	for _, event := range batch.Events {
		payload, err := json.Marshal(event) // #nosec G117 -- Значение раскрытия уже опубликовано контрактом.
		if err != nil {
			return rollback(tx, fmt.Errorf("кодирование события: %w", err))
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO casino_events (block_number, log_index, payload)
			VALUES (?, ?, ?)`, event.BlockNumber, event.LogIndex, string(payload)); err != nil {
			return rollback(tx, fmt.Errorf("сохранение события: %w", err))
		}
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO event_scan (id, genesis, address, last_block, block_hash)
		VALUES (1, ?, ?, ?, ?) ON CONFLICT(id) DO UPDATE
		SET last_block = excluded.last_block, block_hash = excluded.block_hash`,
		batch.Genesis[:], batch.Address[:], batch.To, batch.BlockHash[:])
	if err != nil {
		return rollback(tx, fmt.Errorf("сохранение позиции чтения: %w", err))
	}
	if err := tx.Commit(); err != nil {
		return rollback(tx, fmt.Errorf("подтверждение событий: %w", err))
	}
	return nil
}

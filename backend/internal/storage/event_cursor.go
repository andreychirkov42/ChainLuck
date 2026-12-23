package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/ethereum/go-ethereum/common"
)

type cursorReader interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func (store *Store) EventCursor(ctx context.Context) (EventCursor, error) {
	return readEventCursor(ctx, store.db)
}

func readEventCursor(ctx context.Context, reader cursorReader) (EventCursor, error) {
	var genesis, address, hash []byte
	var block int64
	err := reader.QueryRowContext(ctx, `SELECT genesis, address, last_block, block_hash
		FROM event_scan WHERE id = 1`).Scan(&genesis, &address, &block, &hash)
	if err != nil {
		return EventCursor{}, fmt.Errorf("чтение позиции событий: %w", err)
	}
	if len(genesis) != common.HashLength || len(hash) != common.HashLength || len(address) != common.AddressLength || block < 0 {
		return EventCursor{}, errors.New("повреждена позиция чтения событий")
	}
	cursor := EventCursor{Genesis: common.BytesToHash(genesis), Address: common.BytesToAddress(address),
		BlockNumber: uint64(block), BlockHash: common.BytesToHash(hash)}
	if cursor.Genesis == (common.Hash{}) || cursor.Address == (common.Address{}) || cursor.BlockHash == (common.Hash{}) ||
		cursor.BlockNumber == 0 && cursor.BlockHash != cursor.Genesis {
		return EventCursor{}, errors.New("неверная сеть или блок в позиции событий")
	}
	return cursor, nil
}

func checkEventPosition(cursor EventCursor, err error, batch EventBatch) error {
	if errors.Is(err, sql.ErrNoRows) {
		if batch.From != 0 || batch.PreviousBlockHash != (common.Hash{}) {
			return errors.New("первую пачку событий нужно читать с блока 0")
		}
		return nil
	}
	if err != nil {
		return err
	}
	if cursor.Genesis != batch.Genesis || cursor.Address != batch.Address {
		return errors.New("база событий относится к другой сети или контракту")
	}
	if batch.From != cursor.BlockNumber+1 || batch.PreviousBlockHash != cursor.BlockHash {
		return errors.New("диапазон событий не продолжает сохранённую позицию")
	}
	return nil
}

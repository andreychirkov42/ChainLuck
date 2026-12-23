package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"

	"github.com/ethereum/go-ethereum/common"
	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

type RoundTransaction struct {
	Nonce   uint64
	Genesis common.Hash
	Raw     []byte
}

func (store *Store) OpenRoundTransaction(ctx context.Context, hash common.Hash) (RoundTransaction, error) {
	row := store.db.QueryRowContext(ctx, "SELECT nonce, genesis, raw_tx FROM open_rounds WHERE commitment = ?", hash[:])
	return readTransaction(row)
}

func readTransaction(row *sql.Row) (RoundTransaction, error) {
	var nonceText string
	var genesis, raw []byte
	err := row.Scan(&nonceText, &genesis, &raw)
	if err != nil {
		return RoundTransaction{}, fmt.Errorf("чтение транзакции раунда: %w", err)
	}
	nonce, err := strconv.ParseUint(nonceText, 10, 64)
	if err != nil || strconv.FormatUint(nonce, 10) != nonceText {
		return RoundTransaction{}, errors.New("повреждён nonce транзакции в базе")
	}
	if len(genesis) != common.HashLength || common.BytesToHash(genesis) == (common.Hash{}) || len(raw) == 0 {
		return RoundTransaction{}, errors.New("повреждена запись транзакции раунда")
	}
	return RoundTransaction{Nonce: nonce, Genesis: common.Hash(genesis), Raw: raw}, nil
}

func (store *Store) SaveOpenRoundTransaction(ctx context.Context, hash common.Hash, nonce uint64, genesis common.Hash, raw []byte) (RoundTransaction, error) {
	if genesis == (common.Hash{}) || len(raw) == 0 {
		return RoundTransaction{}, errors.New("для открытия раунда нужны хеш первого блока и подписанная транзакция")
	}
	if _, err := store.Secret(ctx, hash); err != nil {
		return RoundTransaction{}, err
	}
	_, err := store.db.ExecContext(ctx, `INSERT INTO open_rounds (commitment, nonce, genesis, raw_tx)
		VALUES (?, ?, ?, ?) ON CONFLICT(commitment) DO NOTHING`, hash[:], strconv.FormatUint(nonce, 10), genesis[:], raw)
	if err != nil {
		var constraint *sqlite.Error
		if errors.As(err, &constraint) && constraint.Code() == sqlite3.SQLITE_CONSTRAINT_UNIQUE {
			return RoundTransaction{}, errors.New("номер транзакции уже занят другим раундом; сначала проверьте его отправку")
		}
		return RoundTransaction{}, fmt.Errorf("сохранение транзакции открытия раунда: %w", err)
	}
	return store.OpenRoundTransaction(ctx, hash)
}

func (store *Store) Hashes(ctx context.Context) ([]common.Hash, error) {
	rows, err := store.db.QueryContext(ctx, `SELECT hash FROM secrets
		WHERE hash NOT IN (SELECT commitment FROM open_rounds) ORDER BY rowid`)
	if err != nil {
		return nil, fmt.Errorf("чтение свободных хешей: %w", err)
	}
	hashes, readErr := readHashes(rows)
	if closeErr := rows.Close(); closeErr != nil {
		return nil, errors.Join(readErr, fmt.Errorf("закрытие списка хешей: %w", closeErr))
	}
	return hashes, readErr
}

func readHashes(rows *sql.Rows) ([]common.Hash, error) {
	var hashes []common.Hash
	for rows.Next() {
		var data []byte
		if err := rows.Scan(&data); err != nil {
			return nil, fmt.Errorf("чтение хеша: %w", err)
		}
		if len(data) != common.HashLength {
			return nil, errors.New("неверная длина хеша в базе")
		}
		hashes = append(hashes, common.Hash(data))
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("чтение свободных хешей: %w", err)
	}
	return hashes, nil
}

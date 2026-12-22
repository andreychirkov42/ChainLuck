package storage

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/ethereum/go-ethereum/common"
)

const revealSchema = `CREATE TABLE IF NOT EXISTS reveals (
 commitment BLOB PRIMARY KEY NOT NULL CHECK(length(commitment) = 32),
 nonce TEXT NOT NULL UNIQUE,
 genesis BLOB NOT NULL CHECK(length(genesis) = 32),
 raw_tx BLOB NOT NULL CHECK(length(raw_tx) > 0)
) STRICT;
CREATE TRIGGER IF NOT EXISTS check_reveal_nonce AFTER INSERT ON reveals
WHEN EXISTS (SELECT 1 FROM open_rounds WHERE nonce = NEW.nonce)
BEGIN SELECT RAISE(ABORT, 'nonce занят открытием раунда'); END;
CREATE TRIGGER IF NOT EXISTS check_open_nonce AFTER INSERT ON open_rounds
WHEN EXISTS (SELECT 1 FROM reveals WHERE nonce = NEW.nonce)
BEGIN SELECT RAISE(ABORT, 'nonce занят раскрытием'); END;`

func (store *Store) RevealTransaction(ctx context.Context, hash common.Hash) (RoundTransaction, error) {
	row := store.db.QueryRowContext(ctx, "SELECT nonce, genesis, raw_tx FROM reveals WHERE commitment = ?", hash[:])
	return readTransaction(row)
}

func (store *Store) SaveRevealTransaction(ctx context.Context, hash common.Hash, record RoundTransaction) (RoundTransaction, error) {
	if record.Genesis == (common.Hash{}) || len(record.Raw) == 0 {
		return RoundTransaction{}, errors.New("для раскрытия нужны сеть и подписанная транзакция")
	}
	_, err := store.db.ExecContext(ctx, `INSERT INTO reveals (commitment, nonce, genesis, raw_tx)
 SELECT commitment, ?, genesis, ? FROM open_rounds WHERE commitment = ? AND genesis = ?
 ON CONFLICT(commitment) DO NOTHING`, strconv.FormatUint(record.Nonce, 10), record.Raw, hash[:], record.Genesis[:])
	if err != nil {
		return RoundTransaction{}, fmt.Errorf("сохранение раскрытия: %w", err)
	}
	saved, err := store.RevealTransaction(ctx, hash)
	if err != nil {
		return RoundTransaction{}, fmt.Errorf("чтение сохранённого раскрытия: %w", err)
	}
	if saved.Genesis != record.Genesis {
		return RoundTransaction{}, errors.New("раскрытие относится к другой сети")
	}
	return saved, nil
}

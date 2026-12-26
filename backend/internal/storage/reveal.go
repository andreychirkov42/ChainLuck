package storage

import (
	"context"
	"database/sql"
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
CREATE TABLE IF NOT EXISTS checked_reveals (
 commitment BLOB PRIMARY KEY NOT NULL CHECK(length(commitment) = 32),
 tx_hash BLOB NOT NULL CHECK(length(tx_hash) = 32),
 block_hash BLOB NOT NULL CHECK(length(block_hash) = 32)
) STRICT;
CREATE TABLE IF NOT EXISTS retired_reveals (
 tx_hash BLOB PRIMARY KEY NOT NULL CHECK(length(tx_hash) = 32),
 commitment BLOB NOT NULL,
 nonce TEXT NOT NULL,
 genesis BLOB NOT NULL,
 raw_tx BLOB NOT NULL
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

func (store *Store) MarkRevealChecked(ctx context.Context, hash, txHash, blockHash common.Hash, raw []byte) error {
	result, err := store.db.ExecContext(ctx, `INSERT INTO checked_reveals (commitment,tx_hash,block_hash)
 SELECT commitment, ?, ? FROM reveals WHERE commitment = ? AND raw_tx = ?`, txHash[:], blockHash[:], hash[:], raw)
	if err != nil {
		return fmt.Errorf("сохранение проверки раскрытия: %w", err)
	}
	return checkRevealChange(result)
}

func (store *Store) RetireReveal(ctx context.Context, hash, txHash common.Hash, raw []byte) error {
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("начало переноса раскрытия: %w", err)
	}
	result, err := tx.ExecContext(ctx, `INSERT INTO retired_reveals (tx_hash,commitment,nonce,genesis,raw_tx)
 SELECT ?,commitment,nonce,genesis,raw_tx FROM reveals WHERE commitment=? AND raw_tx=?
 AND NOT EXISTS (SELECT 1 FROM checked_reveals WHERE commitment=?)`, txHash[:], hash[:], raw, hash[:])
	if err != nil {
		return rollback(tx, fmt.Errorf("перенос старого раскрытия: %w", err))
	}
	if err := checkRevealChange(result); err != nil {
		return rollback(tx, err)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM reveals WHERE commitment=?", hash[:]); err != nil {
		return rollback(tx, fmt.Errorf("обновление очереди раскрытий: %w", err))
	}
	return tx.Commit()
}

func checkRevealChange(result sql.Result) error {
	count, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("проверка записи раскрытия: %w", err)
	}
	if count != 1 {
		return errors.New("запись раскрытия изменилась во время проверки")
	}
	return nil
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

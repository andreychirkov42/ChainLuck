package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/andreychirkov42/ChainLuck/backend/internal/secrets"
)

func (store *Store) PrepareSecrets(ctx context.Context, target int) (int, error) {
	if target <= 0 {
		return 0, errors.New("размер запаса секретов должен быть положительным")
	}
	tx, err := store.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("начало подготовки секретов: %w", err)
	}
	var count int
	if err := tx.QueryRowContext(ctx,
		"SELECT count(*) FROM secrets WHERE hash NOT IN (SELECT commitment FROM open_rounds)").Scan(&count); err != nil {
		return 0, rollback(tx, fmt.Errorf("подсчёт секретов: %w", err))
	}
	missing := max(target-count, 0)
	for i := 0; i < missing; i++ {
		secret := secrets.Generate()
		hash := secret.Hash()
		if _, err := tx.ExecContext(ctx, insertRecordSQL, hash[:], secret[:]); err != nil {
			return 0, rollback(tx, fmt.Errorf("подготовка запаса секретов: %w", err))
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, rollback(tx, fmt.Errorf("подтверждение запаса секретов: %w", err))
	}
	return missing, nil
}

func rollback(tx *sql.Tx, cause error) error {
	err := tx.Rollback()
	if err != nil && !errors.Is(err, sql.ErrTxDone) {
		return fmt.Errorf("%w; отмена подготовки секретов: %w", cause, err)
	}
	return cause
}

package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

type WorkerLock struct {
	db *sql.DB
	tx *sql.Tx
}

func AcquireWorker(ctx context.Context, path string) (*WorkerLock, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("путь блокировки крупье: %w", err)
	}
	db, err := sql.Open("sqlite", absolute+".worker.db?_txlock=immediate&_busy_timeout=0")
	if err != nil {
		return nil, fmt.Errorf("открытие блокировки крупье: %w", err)
	}
	db.SetMaxOpenConns(1)
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		var sqliteError *sqlite.Error
		if errors.As(err, &sqliteError) && (sqliteError.Code() == sqlite3.SQLITE_BUSY || sqliteError.Code() == sqlite3.SQLITE_LOCKED) {
			err = errors.New("для этой базы уже запущен рабочий процесс крупье")
		}
		return nil, errors.Join(err, db.Close())
	}
	return &WorkerLock{db: db, tx: tx}, nil
}

func (lock *WorkerLock) Close() error {
	err := lock.tx.Rollback()
	if errors.Is(err, sql.ErrTxDone) {
		err = nil
	}
	return errors.Join(err, lock.db.Close())
}

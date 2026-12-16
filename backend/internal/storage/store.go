package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/andreychirkov42/ChainLuck/backend/internal/secrets"
	"github.com/ethereum/go-ethereum/common"
	_ "modernc.org/sqlite"
)

const (
	maxConnections  = 1
	insertRecordSQL = "INSERT INTO secrets (hash, secret) VALUES (?, ?)"
)

type Store struct {
	db *sql.DB
}

func Open(ctx context.Context, path string) (*Store, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("путь к базе не задан")
	}
	db, err := sql.Open("sqlite", path)
	if err != nil {
		return nil, fmt.Errorf("открытие базы: %w", err)
	}
	db.SetMaxOpenConns(maxConnections)
	schema := fmt.Sprintf(`CREATE TABLE IF NOT EXISTS secrets (
		hash BLOB PRIMARY KEY NOT NULL CHECK(length(hash) = %d),
		secret BLOB NOT NULL CHECK(length(secret) = %d)
	) STRICT;
	CREATE TABLE IF NOT EXISTS open_rounds (
		commitment BLOB PRIMARY KEY NOT NULL CHECK(length(commitment) = %d),
		nonce TEXT NOT NULL UNIQUE,
		genesis BLOB NOT NULL CHECK(length(genesis) = %d),
		raw_tx BLOB NOT NULL CHECK(length(raw_tx) > 0)
	) STRICT`, common.HashLength, secrets.Size, common.HashLength, common.HashLength)
	if _, err := db.ExecContext(ctx, schema); err != nil {
		closeErr := db.Close()
		if closeErr != nil {
			return nil, fmt.Errorf("создание таблицы секретов: %w; закрытие базы: %w", err, closeErr)
		}
		return nil, fmt.Errorf("создание таблицы секретов: %w", err)
	}
	return &Store{db: db}, nil
}

func (store *Store) SaveSecret(ctx context.Context, secret secrets.Secret) error {
	hash := secret.Hash()
	_, err := store.db.ExecContext(ctx, insertRecordSQL, hash[:], secret[:])
	if err != nil {
		return fmt.Errorf("сохранение секрета: %w", err)
	}
	return nil
}

func (store *Store) Secret(ctx context.Context, hash common.Hash) (secrets.Secret, error) {
	var data []byte
	err := store.db.QueryRowContext(ctx,
		"SELECT secret FROM secrets WHERE hash = ?", hash[:]).Scan(&data)
	if err != nil {
		return secrets.Secret{}, fmt.Errorf("чтение секрета: %w", err)
	}
	if len(data) != secrets.Size {
		return secrets.Secret{}, errors.New("неверная длина секрета в базе")
	}
	secret := secrets.Secret(data)
	if secret.Hash() != hash {
		return secrets.Secret{}, errors.New("секрет в базе не соответствует хешу")
	}
	return secret, nil
}

func (store *Store) Close() error {
	if err := store.db.Close(); err != nil {
		return fmt.Errorf("закрытие базы: %w", err)
	}
	return nil
}

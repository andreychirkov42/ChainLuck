package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/andreychirkov42/ChainLuck/backend/internal/secrets"
	"github.com/andreychirkov42/ChainLuck/backend/internal/storage"
	"github.com/ethereum/go-ethereum/ethclient"
)

const (
	defaultRPCURL = "http://127.0.0.1:8545"
	defaultDBPath = "croupier.db"
	rpcTimeout    = 5 * time.Second
)

func main() {
	if err := run(); err != nil {
		slog.Error("крупье остановлен", "err", err)
		os.Exit(1)
	}
}

func run() error {
	rpcURL := os.Getenv("RPC_URL")
	if rpcURL == "" {
		rpcURL = defaultRPCURL
	}

	ctx, cancel := context.WithTimeout(context.Background(), rpcTimeout)
	defer cancel()

	client, err := ethclient.DialContext(ctx, rpcURL)
	if err != nil {
		return fmt.Errorf("подключение к %s: %w", rpcURL, err)
	}
	defer client.Close()

	chainID, err := client.ChainID(ctx)
	if err != nil {
		return fmt.Errorf("получение chain id: %w", err)
	}

	block, err := client.BlockNumber(ctx)
	if err != nil {
		return fmt.Errorf("получение номера блока: %w", err)
	}

	slog.Info("подключились к узлу", "rpc", rpcURL, "chainID", chainID, "block", block)
	return createAndSaveSecret(ctx)
}

func createAndSaveSecret(ctx context.Context) error {
	secret := secrets.Generate()
	dbPath := os.Getenv("DB_PATH")
	if dbPath == "" {
		dbPath = defaultDBPath
	}
	store, err := storage.Open(ctx, dbPath)
	if err != nil {
		return err
	}
	saveErr := store.SaveSecret(ctx, secret)
	if err := errors.Join(saveErr, store.Close()); err != nil {
		return err
	}
	slog.Info("секрет сохранён", "hash", secret.Hash().Hex(), "db", dbPath)
	return nil
}

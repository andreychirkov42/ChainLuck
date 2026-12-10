package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/andreychirkov42/ChainLuck/backend/internal/config"
	"github.com/andreychirkov42/ChainLuck/backend/internal/secrets"
	"github.com/andreychirkov42/ChainLuck/backend/internal/storage"
	"github.com/ethereum/go-ethereum/ethclient"
)

const rpcTimeout = 5 * time.Second

func main() {
	if err := run(); err != nil {
		slog.Error("крупье остановлен", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}

	ctx, cancel := context.WithTimeout(context.Background(), rpcTimeout)
	defer cancel()

	client, err := ethclient.DialContext(ctx, cfg.RPCURL)
	if err != nil {
		return errors.New("подключение к узлу: ошибка запроса к узлу")
	}
	defer client.Close()

	chainID, err := client.ChainID(ctx)
	if err != nil {
		return errors.New("получение chain id: ошибка запроса к узлу")
	}

	block, err := client.BlockNumber(ctx)
	if err != nil {
		return errors.New("получение номера блока: ошибка запроса к узлу")
	}

	slog.Info("подключились к узлу", "chainID", chainID, "block", block)
	return createAndSaveSecret(ctx, cfg.DBPath)
}

func createAndSaveSecret(ctx context.Context, dbPath string) error {
	secret := secrets.Generate()
	store, err := storage.Open(ctx, dbPath)
	if err != nil {
		return err
	}
	saveErr := store.SaveSecret(ctx, secret)
	closeErr := store.Close()
	if saveErr != nil {
		if closeErr != nil {
			return fmt.Errorf("%w; %w", saveErr, closeErr)
		}
		return saveErr
	}
	if closeErr != nil {
		return closeErr
	}
	slog.Info("секрет сохранён", "hash", secret.Hash().Hex(), "db", dbPath)
	return nil
}

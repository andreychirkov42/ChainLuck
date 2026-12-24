package main

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"

	"github.com/andreychirkov42/ChainLuck/backend/internal/config"
	"github.com/andreychirkov42/ChainLuck/backend/internal/rounds"
	"github.com/andreychirkov42/ChainLuck/backend/internal/storage"
	"github.com/ethereum/go-ethereum/ethclient"
)

func runWorker(shouldWatch bool) (resultErr error) {
	settings, err := config.LoadWorker()
	if err != nil {
		return err
	}
	cfg, err := config.LoadOpenRound()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	startup, cancel := context.WithTimeout(ctx, rpcTimeout)
	defer cancel()
	client, err := connectQueueNode(startup, cfg.RPCURL)
	if err != nil {
		return err
	}
	defer client.Close()
	guard, err := storage.AcquireWorker(ctx, cfg.DBPath)
	if err != nil {
		return err
	}
	defer func() { resultErr = errors.Join(resultErr, guard.Close()) }()
	store, err := storage.Open(startup, cfg.DBPath)
	if err != nil {
		return err
	}
	cancel()
	action := func(ctx context.Context) error { return processWorker(ctx, client, store, cfg, settings) }
	if shouldWatch {
		return errors.Join(watchEvents(ctx, action, eventPollInterval), store.Close())
	}
	request, finish := context.WithTimeout(ctx, rpcTimeout)
	defer finish()
	return errors.Join(action(request), store.Close())
}

func processWorker(ctx context.Context, client *ethclient.Client, store *storage.Store, cfg config.OpenRound, settings config.Worker) error {
	opener, err := rounds.New(client, store, cfg.Address, cfg.Key)
	if err != nil {
		return err
	}
	return pollQueue(ctx, client, store, cfg.Address, func(ctx context.Context) error {
		result, err := opener.Process(ctx, settings.PoolSize, settings.GasLimit)
		if result.TxHash != ([32]byte{}) {
			slog.Info("операция крупье", "action", result.Action, "hash", result.TxHash.Hex())
		}
		if err != nil {
			return err
		}
		slog.Info("проход крупье завершён", "action", result.Action)
		return nil
	})
}

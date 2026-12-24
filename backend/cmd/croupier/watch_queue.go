package main

import (
	"context"
	"errors"
	"log/slog"
	"math/big"
	"os"
	"os/signal"

	"github.com/andreychirkov42/ChainLuck/backend/internal/config"
	"github.com/andreychirkov42/ChainLuck/backend/internal/rounds"
	"github.com/andreychirkov42/ChainLuck/backend/internal/storage"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/ethclient"
)

const queueChainID = 31337

func runWatchQueue() error {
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
	store, err := storage.Open(startup, cfg.DBPath)
	if err != nil {
		return err
	}
	cancel()
	opener, err := rounds.New(client, store, cfg.Address, cfg.Key)
	if err != nil {
		return errors.Join(err, store.Close())
	}
	attempt := func(ctx context.Context) error {
		return pollQueue(ctx, client, store, cfg.Address, func(ctx context.Context) error { return checkQueue(ctx, opener) })
	}
	return errors.Join(watchEvents(ctx, attempt, eventPollInterval), store.Close())
}

func connectQueueNode(ctx context.Context, url string) (*ethclient.Client, error) {
	client, err := ethclient.DialContext(ctx, url)
	if err != nil {
		return nil, errors.New("подключение к узлу: ошибка запроса к узлу")
	}
	chainID, err := client.ChainID(ctx)
	if err != nil {
		client.Close()
		return nil, eventRequestError(ctx, "проверка сети перед синхронизацией")
	}
	if chainID == nil || chainID.Cmp(big.NewInt(queueChainID)) != 0 {
		client.Close()
		return nil, errors.New("проверка очереди разрешена только в локальной сети 31337")
	}
	return client, nil
}

func pollQueue(ctx context.Context, node eventNode, store *storage.Store, address common.Address, check func(context.Context) error) error {
	if err := syncEvents(ctx, node, store, address); err != nil {
		return err
	}
	cursor, err := store.EventCursor(ctx)
	if err != nil {
		return err
	}
	head, err := node.BlockNumber(ctx)
	if err != nil {
		return eventRequestError(ctx, "проверка синхронизации очереди")
	}
	if cursor.BlockNumber < head {
		return nil
	}
	if cursor.BlockNumber > head {
		return errors.New("узел ещё не дошёл до сохранённого блока")
	}
	return check(ctx)
}

func checkQueue(ctx context.Context, opener rounds.Opener) error {
	events, err := opener.CheckQueue(ctx)
	if err != nil {
		return err
	}
	for _, event := range events {
		slog.Info("проверена готовность раунда", "round", event.RoundID.String(), "deadline", event.Deadline.String())
	}
	slog.Info("проверка очереди завершена", "count", len(events))
	return nil
}

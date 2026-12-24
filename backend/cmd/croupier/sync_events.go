package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"math/big"
	"os"
	"os/signal"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/andreychirkov42/ChainLuck/backend/internal/config"
	"github.com/andreychirkov42/ChainLuck/backend/internal/rounds"
	"github.com/andreychirkov42/ChainLuck/backend/internal/storage"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/ethclient"
)

type eventNode interface {
	casino.LogFilterer
	BlockNumber(context.Context) (uint64, error)
	HeaderByNumber(context.Context, *big.Int) (*types.Header, error)
}

func runEventCommand(command string) error {
	cfg, err := config.LoadContract()
	if err != nil {
		return err
	}
	path, err := config.LoadDBPath()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	startup, cancel := context.WithTimeout(ctx, rpcTimeout)
	defer cancel()
	client, err := ethclient.DialContext(startup, cfg.RPCURL)
	if err != nil {
		return errors.New("подключение к узлу: ошибка запроса к узлу")
	}
	defer client.Close()
	store, err := storage.Open(startup, path)
	if err != nil {
		return err
	}
	cancel()
	var commandErr error
	if command == "pending-bets" {
		commandErr = showPendingBets(ctx, client, store, cfg.Address)
	} else {
		commandErr = processEventCommand(ctx, client, store, cfg.Address, command == "watch-events")
	}
	return errors.Join(commandErr, store.Close())
}

func showPendingBets(parent context.Context, node rounds.BetReader, store *storage.Store, address common.Address) error {
	ctx, cancel := context.WithTimeout(parent, rpcTimeout)
	defer cancel()
	events, err := rounds.PendingBets(ctx, node, store, address)
	if err != nil {
		return err
	}
	for _, event := range events {
		slog.Info("активная ставка", "round", event.RoundID.String(), "deadline", event.Deadline.String(), "block", event.BlockNumber)
	}
	slog.Info("очередь ставок", "count", len(events))
	return nil
}

func processEventCommand(ctx context.Context, client eventNode, store *storage.Store, address common.Address, shouldWatch bool) error {
	attempt := func(ctx context.Context) error {
		return syncEvents(ctx, client, store, address)
	}
	if shouldWatch {
		return watchEvents(ctx, attempt, eventPollInterval)
	}
	request, finish := context.WithTimeout(ctx, rpcTimeout)
	defer finish()
	return attempt(request)
}

func syncEvents(ctx context.Context, node eventNode, store *storage.Store, address common.Address) error {
	reader, err := casino.NewEventReader(node, address)
	if err != nil {
		return err
	}
	head, err := node.BlockNumber(ctx)
	if err != nil {
		return eventRequestError(ctx, "получение номера блока")
	}
	if head > math.MaxInt64 {
		return errors.New("номер блока слишком велик для SQLite")
	}
	batch, err := nextEventBatch(ctx, node, store, address, head)
	if err != nil {
		return err
	}
	if batch.From > head {
		slog.Info("новых блоков нет", "block", head)
		return nil
	}
	batch.BlockHash, err = blockHash(ctx, node, batch.To)
	if err != nil {
		return err
	}
	batch.Events, err = reader.Read(ctx, batch.From, batch.To)
	if err != nil {
		return err
	}
	if err := verifyEventBlocks(ctx, node, batch); err != nil {
		return err
	}
	if err := store.SaveEventBatch(ctx, batch); err != nil {
		return err
	}
	slog.Info("события казино сохранены", "from", batch.From, "to", batch.To, "count", len(batch.Events), "remaining", head-batch.To)
	return nil
}

func nextEventBatch(ctx context.Context, node eventNode, store *storage.Store, address common.Address, head uint64) (storage.EventBatch, error) {
	genesis, err := blockHash(ctx, node, 0)
	if err != nil {
		return storage.EventBatch{}, err
	}
	batch := storage.EventBatch{Genesis: genesis, Address: address}
	cursor, err := store.EventCursor(ctx)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return storage.EventBatch{}, err
	}
	if err == nil {
		if cursor.Genesis != genesis || cursor.Address != address {
			return storage.EventBatch{}, errors.New("база событий относится к другой сети или контракту")
		}
		if cursor.BlockNumber > head {
			return storage.EventBatch{}, errors.New("узел ещё не дошёл до сохранённого блока")
		}
		if err := checkBlockHash(ctx, node, cursor.BlockNumber, cursor.BlockHash); err != nil {
			return storage.EventBatch{}, err
		}
		batch.From = cursor.BlockNumber + 1
		batch.PreviousBlockHash = cursor.BlockHash
	}
	batch.To = min(head, batch.From+casino.MaxEventBlocks-1)
	return batch, nil
}

func verifyEventBlocks(ctx context.Context, node eventNode, batch storage.EventBatch) error {
	for i, event := range batch.Events {
		if event.BlockNumber == batch.To || event.BlockNumber == 0 || i > 0 && event.BlockNumber == batch.Events[i-1].BlockNumber {
			continue
		}
		if err := checkBlockHash(ctx, node, event.BlockNumber, event.BlockHash); err != nil {
			return err
		}
	}
	if err := checkBlockHash(ctx, node, 0, batch.Genesis); err != nil {
		return err
	}
	if batch.From > 0 {
		if err := checkBlockHash(ctx, node, batch.From-1, batch.PreviousBlockHash); err != nil {
			return err
		}
	}
	return checkBlockHash(ctx, node, batch.To, batch.BlockHash)
}

func checkBlockHash(ctx context.Context, node eventNode, number uint64, want common.Hash) error {
	hash, err := blockHash(ctx, node, number)
	if err != nil {
		return err
	}
	if hash != want {
		return fmt.Errorf("хеш блока %d изменился, синхронизация остановлена", number)
	}
	return nil
}

func blockHash(ctx context.Context, node eventNode, number uint64) (common.Hash, error) {
	header, err := node.HeaderByNumber(ctx, new(big.Int).SetUint64(number))
	if err != nil {
		if ctx.Err() != nil {
			return common.Hash{}, ctx.Err()
		}
		return common.Hash{}, fmt.Errorf("чтение блока %d: %w", number, casino.ErrEventRequest)
	}
	if header == nil || header.Number == nil || !header.Number.IsUint64() || header.Number.Uint64() != number {
		return common.Hash{}, fmt.Errorf("узел вернул неверный заголовок блока %d", number)
	}
	return header.Hash(), nil
}

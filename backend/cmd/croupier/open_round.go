package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/andreychirkov42/ChainLuck/backend/internal/config"
	"github.com/andreychirkov42/ChainLuck/backend/internal/rounds"
	"github.com/andreychirkov42/ChainLuck/backend/internal/storage"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/ethclient"
)

func runOpenRound(value string) error {
	commitment, err := parseCommitment(value)
	if err != nil {
		return err
	}
	cfg, err := config.LoadOpenRound()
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
	store, err := storage.Open(ctx, cfg.DBPath)
	if err != nil {
		return err
	}
	openErr := openRound(ctx, client, store, cfg, commitment)
	closeErr := store.Close()
	if openErr != nil {
		if closeErr != nil {
			return fmt.Errorf("%w; %w", openErr, closeErr)
		}
		return openErr
	}
	return closeErr
}

func parseCommitment(value string) (common.Hash, error) {
	if len(value) != len("0x")+2*common.HashLength || !strings.HasPrefix(value, "0x") {
		return common.Hash{}, errors.New("HASH должен содержать 0x и 64 шестнадцатеричных символа")
	}
	data, err := hexutil.Decode(value)
	if err != nil {
		return common.Hash{}, errors.New("HASH должен содержать 0x и 64 шестнадцатеричных символа")
	}
	return common.BytesToHash(data), nil
}

func openRound(ctx context.Context, client *ethclient.Client, store *storage.Store, cfg config.OpenRound, commitment common.Hash) error {
	opener, err := rounds.New(client, store, cfg.Address, cfg.Key)
	if err != nil {
		return err
	}
	txHash, err := opener.Open(ctx, commitment)
	if txHash != (common.Hash{}) {
		slog.Info("транзакция открытия раунда", "hash", txHash.Hex(), "commitment", commitment.Hex())
	}
	if err != nil {
		return err
	}
	if txHash == (common.Hash{}) {
		return errors.New("открытие раунда не вернуло хеш транзакции")
	}
	waitCtx, cancel := context.WithTimeout(context.Background(), rpcTimeout)
	defer cancel()
	if err := rounds.WaitReceipt(waitCtx, client, txHash); err != nil {
		return err
	}
	slog.Info("транзакция открытия раунда включена в блок", "hash", txHash.Hex(), "commitment", commitment.Hex())
	return nil
}

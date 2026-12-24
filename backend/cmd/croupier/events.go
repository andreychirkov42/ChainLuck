package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/andreychirkov42/ChainLuck/backend/internal/config"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/ethclient"
)

func showEvents(fromValue, toValue string) error {
	from, to, err := parseEventRange(fromValue, toValue)
	if err != nil {
		return err
	}
	cfg, err := config.LoadContract()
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
	latest, err := client.BlockNumber(ctx)
	if err != nil {
		return errors.New("получение номера блока: ошибка запроса к узлу")
	}
	if to > latest {
		return errors.New("конец диапазона больше последнего блока узла")
	}
	reader, err := casino.NewEventReader(client, cfg.Address)
	if err != nil {
		return err
	}
	events, err := reader.Read(ctx, from, to)
	if err != nil {
		return err
	}
	for _, event := range events {
		logEvent(event)
	}
	slog.Info("события казино прочитаны", "from", from, "to", to, "count", len(events))
	return nil
}

func parseEventRange(fromValue, toValue string) (uint64, uint64, error) {
	from, err := parseBlockNumber(fromValue)
	if err != nil {
		return 0, 0, err
	}
	to, err := parseBlockNumber(toValue)
	if err != nil {
		return 0, 0, err
	}
	if from > to || to-from >= casino.MaxEventBlocks {
		return 0, 0, fmt.Errorf("нужен диапазон от 1 до %d блоков", casino.MaxEventBlocks)
	}
	return from, to, nil
}

func parseBlockNumber(value string) (uint64, error) {
	block, err := strconv.ParseUint(value, 10, 64)
	if err != nil || strconv.FormatUint(block, 10) != value {
		return 0, errors.New("номера блоков должны быть целыми неотрицательными числами без знака и ведущих нулей")
	}
	return block, nil
}

func logEvent(event casino.Event) {
	fields := []any{"block", event.BlockNumber, "blockHash", event.BlockHash.Hex(), "tx", event.TxHash.Hex(), "logIndex", event.LogIndex}
	if event.RoundID != nil {
		fields = append(fields, "round", event.RoundID.String())
	}
	if event.Name == "RoundOpened" {
		fields = append(fields, "commitment", event.Commitment.Hex())
	}
	if event.Player != (common.Address{}) {
		fields = append(fields, "player", event.Player.Hex())
	}
	if event.Amount != nil {
		fields = append(fields, "amountWei", event.Amount.String())
	}
	if event.Payout != nil {
		fields = append(fields, "payoutWei", event.Payout.String())
	}
	if event.Name == "BetPlaced" {
		fields = append(fields, "playerSeed", event.PlayerSeed.Hex(), "deadline", event.Deadline.String(), "game", event.Game, "choice", event.Choice)
	}
	if event.Name == "RoundSettled" {
		fields = append(fields, "game", event.Game, "result", event.Result)
	}
	slog.Info(event.Name, fields...)
}

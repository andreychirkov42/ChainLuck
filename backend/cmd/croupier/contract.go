package main

import (
	"context"
	"errors"
	"log/slog"
	"math/big"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/andreychirkov42/ChainLuck/backend/internal/config"
	"github.com/ethereum/go-ethereum/ethclient"
)

func runCommand(args []string) error {
	if len(args) == 0 {
		return run()
	}
	if len(args) == 1 && args[0] == "contract" {
		return showContract()
	}
	if len(args) == 2 && args[0] == "open-round" {
		return runOpenRound(args[1])
	}
	if len(args) == 3 && args[0] == "events" {
		return showEvents(args[1], args[2])
	}
	if len(args) == 1 && args[0] == "sync-events" {
		return runSyncEvents()
	}
	if len(args) == 1 && args[0] == "watch-events" {
		return runEventCommand(true)
	}
	if len(args) == 2 && args[0] == "bet" {
		return showBet(args[1])
	}
	if len(args) == 2 && args[0] == "check-reveal" {
		return runCheckReveal(args[1])
	}
	return errors.New("использование: croupier [contract | bet ROUND_ID | check-reveal ROUND_ID | open-round HASH | events FROM_BLOCK TO_BLOCK | sync-events | watch-events]")
}

func showContract() error {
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
	chainID, err := client.ChainID(ctx)
	if err != nil {
		return errors.New("получение chain id: ошибка запроса к узлу")
	}
	block, err := client.BlockNumber(ctx)
	if err != nil {
		return errors.New("получение номера блока: ошибка запроса к узлу")
	}
	contract, err := casino.New(client, cfg.Address)
	if err != nil {
		return err
	}
	state, err := contract.State(ctx, new(big.Int).SetUint64(block))
	if err != nil {
		return err
	}
	slog.Info("состояние казино", "address", cfg.Address.Hex(), "croupier", state.Croupier.Hex(),
		"rounds", state.RoundCount.String(), "chainID", chainID, "block", block)
	return nil
}

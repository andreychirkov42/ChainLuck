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

const maxRoundIDBits = 256

func showBet(value string) error {
	round, err := parseRoundID(value)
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
	block, err := client.BlockNumber(ctx)
	if err != nil {
		return eventRequestError(ctx, "получение номера блока")
	}
	contract, err := casino.New(client, cfg.Address)
	if err != nil {
		return err
	}
	bet, err := contract.Bet(ctx, round, new(big.Int).SetUint64(block))
	if err != nil {
		return err
	}
	slog.Info("состояние ставки", "round", round.String(), "block", block, "commitment", bet.Commitment.Hex(),
		"player", bet.Player.Hex(), "amountWei", bet.Amount.String(), "deadline", bet.Deadline.String(), "status", bet.Status)
	return nil
}
func parseRoundID(value string) (*big.Int, error) {
	round, ok := new(big.Int).SetString(value, 10)
	if !ok || round.Sign() <= 0 || round.BitLen() > maxRoundIDBits || round.String() != value {
		return nil, errors.New("ROUND_ID должен быть положительным десятичным числом uint256 без знака и ведущих нулей")
	}
	return round, nil
}

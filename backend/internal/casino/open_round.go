package casino

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"math/big"

	"github.com/ethereum/go-ethereum/accounts/abi/bind/v2"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

func (casino Casino) OpenRoundData(hash common.Hash) ([]byte, error) {
	data, err := casino.abi.Pack("openRound", hash)
	if err != nil {
		return nil, errors.New("кодирование вызова openRound: неверный интерфейс контракта")
	}
	return data, nil
}

func (casino Casino) PrepareOpenRound(ctx context.Context, backend bind.ContractTransactor,
	key *ecdsa.PrivateKey, chainID *big.Int, hash common.Hash) (*types.Transaction, error) {
	if key == nil || chainID == nil || chainID.Sign() <= 0 || backend == nil {
		return nil, errors.New("для подготовки раунда нужны клиент, ключ и положительный номер сети")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	opts := bind.NewKeyedTransactor(key, chainID)
	opts.Context = ctx
	opts.NoSend = true
	opts.Value = new(big.Int)
	contract := bind.NewBoundContract(casino.address, casino.abi, nil, backend, nil)
	tx, err := contract.Transact(opts, "openRound", hash)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, errors.New("подготовка openRound: ошибка запроса к узлу или подписи")
	}
	return tx, nil
}

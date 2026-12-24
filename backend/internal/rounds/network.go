package rounds

import (
	"context"
	"errors"
	"math/big"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"

	"github.com/ethereum/go-ethereum/common"
)

const localChainID = 31337

type networkState struct {
	chainID   *big.Int
	genesis   common.Hash
	block     *big.Int
	blockHash common.Hash
	timestamp uint64
}

func (opener Opener) network(ctx context.Context) (networkState, error) {
	chainID, err := opener.client.ChainID(ctx)
	if err != nil {
		return networkState{}, casino.ReadError(ctx, "получение номера сети", err)
	}
	if chainID == nil || chainID.Cmp(big.NewInt(localChainID)) != 0 {
		return networkState{}, errors.New("операции крупье разрешены только в локальной сети 31337")
	}
	genesis, err := opener.client.HeaderByNumber(ctx, big.NewInt(0))
	if err != nil {
		return networkState{}, casino.ReadError(ctx, "чтение первого блока", err)
	}
	if genesis == nil || genesis.Number == nil || genesis.Number.Sign() != 0 {
		return networkState{}, errors.New("узел вернул неверный первый блок")
	}
	head, err := opener.client.HeaderByNumber(ctx, nil)
	if err != nil {
		return networkState{}, casino.ReadError(ctx, "чтение последнего блока", err)
	}
	if head == nil || head.Number == nil || head.Number.Sign() < 0 {
		return networkState{}, errors.New("узел вернул неверный номер блока")
	}
	return networkState{chainID: new(big.Int).Set(chainID), genesis: genesis.Hash(), block: new(big.Int).Set(head.Number),
		blockHash: head.Hash(), timestamp: head.Time}, nil
}

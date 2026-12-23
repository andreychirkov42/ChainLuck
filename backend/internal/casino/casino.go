package casino

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"strings"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/common"
)

const contractABI = `[
	{
		"type": "function",
		"name": "reveal",
		"stateMutability": "nonpayable",
		"inputs": [{"name": "roundId", "type": "uint256"}, {"name": "secret", "type": "bytes32"}],
		"outputs": []
	},
	{
		"type": "function",
		"name": "commitments",
		"stateMutability": "view",
		"inputs": [{"name": "roundId", "type": "uint256"}],
		"outputs": [{"type": "bytes32"}]
	},
	{
		"type": "function",
		"name": "bets",
		"stateMutability": "view",
		"inputs": [{"name": "roundId", "type": "uint256"}],
		"outputs": [
			{"name": "player", "type": "address"},
			{"name": "amount", "type": "uint256"},
			{"name": "playerSeed", "type": "bytes32"},
			{"name": "deadline", "type": "uint256"},
			{"name": "status", "type": "uint8"}
		]
	},
	{
		"type": "function",
		"name": "croupier",
		"stateMutability": "view",
		"inputs": [],
		"outputs": [{"type": "address"}]
	},
	{
		"type": "function",
		"name": "roundCount",
		"stateMutability": "view",
		"inputs": [],
		"outputs": [{"type": "uint256"}]
	},
	{
		"type": "function",
		"name": "openRound",
		"stateMutability": "nonpayable",
		"inputs": [{"name": "_commitment", "type": "bytes32"}],
		"outputs": [{"type": "uint256"}]
	},
	{
		"type": "event",
		"name": "RoundOpened",
		"inputs": [
			{"name": "roundId", "type": "uint256", "indexed": true},
			{"name": "commitment", "type": "bytes32", "indexed": false}
		]
	},
	{
		"type": "event",
		"name": "BetPlaced",
		"inputs": [
			{"name": "roundId", "type": "uint256", "indexed": true},
			{"name": "player", "type": "address", "indexed": true},
			{"name": "amount", "type": "uint256", "indexed": false},
			{"name": "playerSeed", "type": "bytes32", "indexed": false},
			{"name": "deadline", "type": "uint256", "indexed": false}
		]
	}
]`

const abiWordSize = 32

type Caller interface {
	CallContract(context.Context, ethereum.CallMsg, *big.Int) ([]byte, error)
}

type Casino struct {
	client  Caller
	address common.Address
	abi     abi.ABI
}

type State struct {
	Croupier   common.Address
	RoundCount *big.Int
}

func New(client Caller, address common.Address) (Casino, error) {
	if client == nil || address == (common.Address{}) {
		return Casino{}, errors.New("для чтения казино нужны клиент и ненулевой адрес")
	}
	contract, err := abi.JSON(strings.NewReader(contractABI))
	if err != nil {
		return Casino{}, fmt.Errorf("чтение интерфейса казино: %w", err)
	}
	return Casino{client: client, address: address, abi: contract}, nil
}

func (casino Casino) State(ctx context.Context, block *big.Int) (State, error) {
	if block == nil || block.Sign() < 0 {
		return State{}, errors.New("нужен неотрицательный номер блока")
	}
	block = new(big.Int).Set(block)
	ownerValues, err := casino.call(ctx, "croupier", block)
	if err != nil {
		return State{}, err
	}
	owner, ok := ownerValues[0].(common.Address)
	if !ok {
		return State{}, errors.New("контракт вернул неверный адрес крупье")
	}
	countValues, err := casino.call(ctx, "roundCount", block)
	if err != nil {
		return State{}, err
	}
	count, ok := countValues[0].(*big.Int)
	if !ok || count == nil || count.Sign() < 0 {
		return State{}, errors.New("контракт вернул неверное число раундов")
	}
	return State{Croupier: owner, RoundCount: count}, nil
}

func (casino Casino) call(ctx context.Context, method string, block *big.Int, args ...any) ([]any, error) {
	data, err := casino.abi.Pack(method, args...)
	if err != nil {
		return nil, fmt.Errorf("кодирование вызова %s: %w", method, err)
	}
	result, err := casino.client.CallContract(ctx, ethereum.CallMsg{To: &casino.address, Data: data}, block)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, fmt.Errorf("%s: ошибка запроса к узлу", method)
	}
	outputCount := len(casino.abi.Methods[method].Outputs)
	if len(result) != abiWordSize*outputCount {
		return nil, fmt.Errorf("%s: неверный размер ответа контракта", method)
	}
	values, err := casino.abi.Unpack(method, result)
	if err != nil || len(values) != outputCount {
		return nil, fmt.Errorf("%s: неверный ответ контракта", method)
	}
	return values, nil
}

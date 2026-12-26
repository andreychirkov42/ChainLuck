package rounds

import (
	"context"
	"crypto/ecdsa"
	"errors"
	"fmt"
	"math/big"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/andreychirkov42/ChainLuck/backend/internal/storage"
	"github.com/ethereum/go-ethereum/accounts/abi/bind/v2"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

type Backend interface {
	bind.ContractTransactor
	casino.Caller
	ChainID(context.Context) (*big.Int, error)
	NonceAt(context.Context, common.Address, *big.Int) (uint64, error)
	TransactionReceipt(context.Context, common.Hash) (*types.Receipt, error)
}

type Opener struct {
	client   Backend
	store    *storage.Store
	contract casino.Casino
	address  common.Address
	key      *ecdsa.PrivateKey
}

func New(client Backend, store *storage.Store, address common.Address, key *ecdsa.PrivateKey) (Opener, error) {
	if client == nil || store == nil || key == nil {
		return Opener{}, errors.New("для открытия раунда нужны клиент, база и ключ крупье")
	}
	contract, err := casino.New(client, address)
	if err != nil {
		return Opener{}, err
	}
	return Opener{client: client, store: store, contract: contract, address: address, key: key}, nil
}

func (opener Opener) Open(ctx context.Context, commitment common.Hash) (common.Hash, error) {
	if _, err := opener.store.Secret(ctx, commitment); err != nil {
		return common.Hash{}, fmt.Errorf("секрет для открытия раунда: %w", err)
	}
	network, err := opener.network(ctx)
	if err != nil {
		return common.Hash{}, err
	}
	state, err := opener.contract.State(ctx, network.block)
	if err != nil {
		return common.Hash{}, err
	}
	if state.Croupier != crypto.PubkeyToAddress(opener.key.PublicKey) {
		return common.Hash{}, errors.New("ключ не соответствует адресу крупье в контракте")
	}
	tx, err := opener.transaction(ctx, network, commitment)
	if err != nil {
		return common.Hash{}, err
	}
	return opener.send(ctx, tx)
}

func (opener Opener) send(ctx context.Context, tx *types.Transaction) (common.Hash, error) {
	hash := tx.Hash()
	isIncluded, err := included(ctx, opener.client, hash)
	if err != nil || isIncluded {
		return hash, err
	}
	return opener.broadcast(ctx, tx)
}

func (opener Opener) broadcast(ctx context.Context, tx *types.Transaction) (common.Hash, error) {
	hash := tx.Hash()
	if err := opener.client.SendTransaction(ctx, tx); err != nil {
		known, _, lookupErr := opener.client.TransactionByHash(ctx, hash)
		if lookupErr == nil && known != nil && known.Hash() == hash {
			return hash, nil
		}
		return hash, requestError(ctx, "отправка транзакции "+hash.Hex())
	}
	return hash, nil
}

func requestError(ctx context.Context, operation string) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("%s: %w", operation, err)
	}
	return errors.New(operation + ": ошибка запроса к узлу")
}

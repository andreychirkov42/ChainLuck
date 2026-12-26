package rounds

import (
	"context"
	"database/sql"
	"errors"
	"math/big"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/andreychirkov42/ChainLuck/backend/internal/config"
	"github.com/andreychirkov42/ChainLuck/backend/internal/storage"
	"github.com/ethereum/go-ethereum/accounts/abi"
	"github.com/ethereum/go-ethereum/accounts/abi/bind/v2"
	"github.com/ethereum/go-ethereum/common"
)

func (opener Opener) Reveal(ctx context.Context, round *big.Int, gasLimit uint64) (common.Hash, error) {
	network, err := opener.network(ctx)
	if err != nil {
		return common.Hash{}, err
	}
	return opener.revealAt(ctx, network, round, gasLimit)
}

func (opener Opener) revealAt(ctx context.Context, network networkState, round *big.Int, gasLimit uint64) (common.Hash, error) {
	state, err := opener.revealStateAt(ctx, round, network)
	if err != nil {
		return common.Hash{}, err
	}
	data, err := opener.contract.RevealData(round, state.secret)
	if err != nil {
		return common.Hash{}, err
	}
	record, err := opener.store.RevealTransaction(ctx, state.bet.Commitment)
	if errors.Is(err, sql.ErrNoRows) {
		if err := opener.checkActive(ctx, state); err != nil {
			return common.Hash{}, err
		}
		record, err = opener.saveReveal(ctx, state, data, gasLimit)
	}
	if err != nil {
		return common.Hash{}, err
	}
	tx, err := opener.restoreTransaction(state.network, record, data)
	if err != nil {
		return common.Hash{}, err
	}
	hash := tx.Hash()
	receipt, err := readReceipt(ctx, opener.client, hash)
	if err != nil {
		return hash, err
	}
	if receipt != nil {
		if receipt.BlockNumber.Cmp(state.network.block) > 0 {
			return hash, ErrQueueChanged
		}
		if state.bet.Status != casino.BetSettled {
			return hash, errors.New("квитанция раскрытия не подтверждена состоянием ставки")
		}
		return hash, opener.checkHeader(ctx, receipt.BlockNumber, receipt.BlockHash)
	}
	if err := opener.checkActive(ctx, state); err != nil {
		return hash, err
	}
	return opener.broadcast(ctx, tx)
}

func (opener Opener) saveReveal(ctx context.Context, state revealState, data []byte, gasLimit uint64) (storage.RoundTransaction, error) {
	if gasLimit < config.MinRevealGas || gasLimit > config.MaxRevealGas {
		return storage.RoundTransaction{}, errors.New("недопустимый лимит газа для раскрытия")
	}
	opts := bind.NewKeyedTransactor(opener.key, state.network.chainID)
	opts.Context = ctx
	opts.GasLimit = gasLimit
	opts.NoSend = true
	contract := bind.NewBoundContract(opener.address, abi.ABI{}, nil, opener.client, nil)
	tx, err := contract.RawTransact(opts, data)
	if err != nil {
		return storage.RoundTransaction{}, requestError(ctx, "подготовка раскрытия")
	}
	raw, err := tx.MarshalBinary()
	if err != nil {
		return storage.RoundTransaction{}, errors.New("не удалось закодировать раскрытие")
	}
	record := storage.RoundTransaction{Nonce: tx.Nonce(), Genesis: state.network.genesis, Raw: raw}
	return opener.store.SaveRevealTransaction(ctx, state.bet.Commitment, record)
}

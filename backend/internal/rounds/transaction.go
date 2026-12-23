package rounds

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"math/big"

	"github.com/andreychirkov42/ChainLuck/backend/internal/storage"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

func (opener Opener) transaction(ctx context.Context, network networkState, commitment common.Hash) (*types.Transaction, error) {
	record, err := opener.store.OpenRoundTransaction(ctx, commitment)
	if errors.Is(err, sql.ErrNoRows) {
		tx, err := opener.contract.PrepareOpenRound(ctx, opener.client, opener.key, network.chainID, commitment)
		if err != nil {
			return nil, err
		}
		raw, err := tx.MarshalBinary()
		if err != nil {
			return nil, errors.New("не удалось закодировать подписанную транзакцию")
		}
		record, err = opener.store.SaveOpenRoundTransaction(ctx, commitment, tx.Nonce(), network.genesis, raw)
		if err != nil {
			return nil, err
		}
	} else if err != nil {
		return nil, err
	}
	data, err := opener.contract.OpenRoundData(commitment)
	if err != nil {
		return nil, err
	}
	return opener.restoreTransaction(network, record, data)
}

func (opener Opener) restoreTransaction(network networkState, record storage.RoundTransaction, data []byte) (*types.Transaction, error) {
	if record.Genesis != network.genesis {
		return nil, errors.New("сохранённая транзакция относится к другой локальной сети")
	}
	var tx types.Transaction
	if err := tx.UnmarshalBinary(record.Raw); err != nil {
		return nil, errors.New("повреждена подписанная транзакция в базе")
	}
	if err := opener.validateTransaction(&tx, network.chainID, record.Nonce, data); err != nil {
		return nil, err
	}
	return &tx, nil
}

func (opener Opener) validateTransaction(tx *types.Transaction, chainID *big.Int, nonce uint64, data []byte) error {
	if !tx.Protected() || tx.ChainId().Cmp(chainID) != 0 {
		return errors.New("сохранённая транзакция относится к другой сети")
	}
	sender, err := types.Sender(types.LatestSignerForChainID(chainID), tx)
	if err != nil {
		return errors.New("неверная подпись сохранённой транзакции")
	}
	if sender != crypto.PubkeyToAddress(opener.key.PublicKey) {
		return errors.New("транзакция подписана другим крупье")
	}
	if tx.To() == nil || *tx.To() != opener.address {
		return errors.New("сохранённая транзакция адресована другому контракту")
	}
	if tx.Value().Sign() != 0 {
		return errors.New("транзакция крупье не должна переводить деньги")
	}
	if tx.Nonce() != nonce {
		return errors.New("номер транзакции не совпадает с записью в базе")
	}
	if !bytes.Equal(tx.Data(), data) {
		return errors.New("данные транзакции не соответствуют действию крупье")
	}
	return nil
}

package rounds

import (
	"bytes"
	"context"
	"database/sql"
	"errors"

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
	if record.Genesis != network.genesis {
		return nil, errors.New("сохранённая транзакция относится к другой локальной сети")
	}
	var tx types.Transaction
	if err := tx.UnmarshalBinary(record.Raw); err != nil {
		return nil, errors.New("повреждена подписанная транзакция в базе")
	}
	data, err := opener.contract.OpenRoundData(commitment)
	if err != nil {
		return nil, err
	}
	sender, err := types.Sender(types.LatestSignerForChainID(network.chainID), &tx)
	if err != nil || !tx.Protected() || tx.ChainId().Cmp(network.chainID) != 0 ||
		sender != crypto.PubkeyToAddress(opener.key.PublicKey) || tx.To() == nil || *tx.To() != opener.address ||
		tx.Value().Sign() != 0 || tx.Nonce() != record.Nonce || !bytes.Equal(tx.Data(), data) {
		return nil, errors.New("подписанная транзакция не соответствует сети, крупье, контракту или хешу")
	}
	return &tx, nil
}

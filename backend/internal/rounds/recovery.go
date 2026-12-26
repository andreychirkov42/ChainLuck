package rounds

import (
	"context"
	"errors"
	"math/big"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/andreychirkov42/ChainLuck/backend/internal/config"
	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

func canReveal(bet casino.BetState, network networkState) bool {
	return bet.Status == casino.BetActive && bet.Deadline.Cmp(new(big.Int).SetUint64(network.timestamp)) >= 0
}

func (opener Opener) confirmReveal(ctx context.Context, network networkState, bet casino.BetState,
	tx *types.Transaction, raw []byte, receipt *types.Receipt) error {
	if err := opener.checkHeader(ctx, receipt.BlockNumber, receipt.BlockHash); err != nil {
		return err
	}
	if err := opener.checkLatest(ctx, network); err != nil {
		return err
	}
	if receipt.Status == types.ReceiptStatusSuccessful {
		if bet.Status != casino.BetSettled {
			return errors.New("подтверждённое раскрытие не совпадает с состоянием ставки")
		}
	} else if canReveal(bet, network) {
		if tx.Gas() < config.MinRevealGas {
			return opener.store.RetireReveal(ctx, bet.Commitment, tx.Hash(), raw)
		}
		return errors.New("раскрытие активной ставки отклонено контрактом")
	}
	return opener.store.MarkRevealChecked(ctx, bet.Commitment, tx.Hash(), receipt.BlockHash, raw)
}

func (opener Opener) unconfirmedReveal(ctx context.Context, network networkState, bet casino.BetState,
	tx *types.Transaction, raw []byte) (bool, error) {
	if canReveal(bet, network) && tx.Gas() >= config.MinRevealGas {
		return true, nil
	}
	_, _, err := opener.client.TransactionByHash(ctx, tx.Hash())
	if err == nil {
		return false, ErrQueueChanged
	}
	if !errors.Is(err, ethereum.NotFound) {
		return false, casino.ReadError(ctx, "проверка отправленного раскрытия", err)
	}
	address := crypto.PubkeyToAddress(opener.key.PublicKey)
	nonce, err := opener.client.PendingNonceAt(ctx, address)
	if err != nil {
		return false, casino.ReadError(ctx, "проверка номера раскрытия", err)
	}
	if nonce > tx.Nonce() {
		confirmed, err := opener.client.NonceAt(ctx, address, network.block)
		if err != nil {
			return false, casino.ReadError(ctx, "чтение подтверждённого номера транзакции", err)
		}
		if confirmed <= tx.Nonce() {
			return false, ErrQueueChanged
		}
	} else if nonce < tx.Nonce() {
		return true, nil
	}
	if err := opener.checkLatest(ctx, network); err != nil {
		return false, err
	}
	return false, opener.store.RetireReveal(ctx, bet.Commitment, tx.Hash(), raw)
}

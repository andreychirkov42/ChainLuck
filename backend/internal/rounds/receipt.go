package rounds

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

type ReceiptReader interface {
	TransactionReceipt(context.Context, common.Hash) (*types.Receipt, error)
}

var errFailedReceipt = errors.New("транзакция завершилась ошибкой в блоке")

func included(ctx context.Context, client ReceiptReader, hash common.Hash) (bool, error) {
	receipt, err := readReceipt(ctx, client, hash)
	return receipt != nil, err
}

func readReceipt(ctx context.Context, client ReceiptReader, hash common.Hash) (*types.Receipt, error) {
	receipt, err := client.TransactionReceipt(ctx, hash)
	if errors.Is(err, ethereum.NotFound) {
		return nil, nil
	}
	if err != nil {
		return nil, casino.ReadError(ctx, "чтение квитанции "+hash.Hex(), err)
	}
	if receipt == nil || receipt.TxHash != hash || receipt.BlockNumber == nil ||
		receipt.BlockNumber.Sign() < 0 || receipt.BlockHash == (common.Hash{}) {
		return nil, fmt.Errorf("неверная квитанция транзакции %s", hash.Hex())
	}
	if receipt.Status == types.ReceiptStatusFailed {
		return receipt, fmt.Errorf("%w: %s", errFailedReceipt, hash.Hex())
	}
	if receipt.Status != types.ReceiptStatusSuccessful {
		return nil, fmt.Errorf("неверный статус квитанции %s", hash.Hex())
	}
	return receipt, nil
}

func WaitReceipt(ctx context.Context, client ReceiptReader, hash common.Hash) error {
	const pollInterval = 250 * time.Millisecond
	ticker := time.NewTicker(pollInterval)
	defer ticker.Stop()
	for {
		isIncluded, err := included(ctx, client, hash)
		if err != nil || isIncluded {
			return err
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("ожидание транзакции %s: %w", hash.Hex(), ctx.Err())
		case <-ticker.C:
		}
	}
}

package rounds

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

type ReceiptReader interface {
	TransactionReceipt(context.Context, common.Hash) (*types.Receipt, error)
}

func included(ctx context.Context, client ReceiptReader, hash common.Hash) (bool, error) {
	receipt, err := client.TransactionReceipt(ctx, hash)
	if errors.Is(err, ethereum.NotFound) {
		return false, nil
	}
	if err != nil {
		return false, requestError(ctx, "чтение квитанции "+hash.Hex())
	}
	if receipt == nil || receipt.TxHash != hash || receipt.BlockNumber == nil ||
		receipt.BlockNumber.Sign() < 0 || receipt.BlockHash == (common.Hash{}) {
		return false, fmt.Errorf("неверная квитанция транзакции %s", hash.Hex())
	}
	if receipt.Status != types.ReceiptStatusSuccessful {
		return false, fmt.Errorf("транзакция %s завершилась ошибкой в блоке", hash.Hex())
	}
	return true, nil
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

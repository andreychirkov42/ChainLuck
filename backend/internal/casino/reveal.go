package casino

import (
	"bytes"
	"errors"
	"math/big"

	"github.com/andreychirkov42/ChainLuck/backend/internal/secrets"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

func (casino Casino) RevealData(round *big.Int, secret secrets.Secret) ([]byte, error) {
	if round == nil || round.Sign() <= 0 || round.BitLen() > roundIDBits {
		return nil, errors.New("неверный номер раунда для раскрытия")
	}
	data, err := casino.abi.Pack("reveal", round, [32]byte(secret))
	if err != nil {
		return nil, errors.New("кодирование вызова reveal: неверный интерфейс контракта")
	}
	return data, nil
}

func (casino Casino) MatchesOpening(receipt *types.Receipt, round *big.Int, commitment common.Hash) bool {
	if receipt == nil || receipt.BlockNumber == nil || !receipt.BlockNumber.IsUint64() ||
		round == nil || round.Sign() <= 0 || round.BitLen() > roundIDBits {
		return false
	}
	for _, log := range receipt.Logs {
		if log == nil || log.Removed || log.Address != casino.address || log.TxHash != receipt.TxHash ||
			log.BlockNumber != receipt.BlockNumber.Uint64() || log.BlockHash != receipt.BlockHash {
			continue
		}
		if len(log.Topics) == 2 && log.Topics[0] == casino.abi.Events["RoundOpened"].ID &&
			log.Topics[1] == common.BigToHash(round) && bytes.Equal(log.Data, commitment[:]) {
			return true
		}
	}
	return false
}

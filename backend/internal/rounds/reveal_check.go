package rounds

import (
	"context"
	"errors"
	"fmt"
	"math/big"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/andreychirkov42/ChainLuck/backend/internal/secrets"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

type revealState struct {
	network networkState
	bet     casino.BetState
	secret  secrets.Secret
}

func (opener Opener) CheckReveal(ctx context.Context, round *big.Int) error {
	state, err := opener.revealState(ctx, round)
	if err != nil {
		return err
	}
	return opener.checkActive(ctx, state)
}

func (opener Opener) revealState(ctx context.Context, round *big.Int) (revealState, error) {
	network, err := opener.network(ctx)
	if err != nil {
		return revealState{}, err
	}
	return opener.revealStateAt(ctx, round, network)
}

func (opener Opener) revealStateAt(ctx context.Context, round *big.Int, network networkState) (revealState, error) {
	state, err := opener.contract.State(ctx, network.block)
	if err != nil {
		return revealState{}, err
	}
	if state.Croupier != crypto.PubkeyToAddress(opener.key.PublicKey) {
		return revealState{}, errors.New("ключ не соответствует адресу крупье в контракте")
	}
	if round == nil || round.Sign() <= 0 || round.Cmp(state.RoundCount) > 0 {
		return revealState{}, errors.New("неизвестный раунд для раскрытия")
	}
	bet, err := opener.contract.Bet(ctx, round, network.block)
	if err != nil {
		return revealState{}, err
	}
	if err := opener.checkOpening(ctx, network, round, bet.Commitment); err != nil {
		return revealState{}, err
	}
	secret, err := opener.store.Secret(ctx, bet.Commitment)
	if err != nil {
		return revealState{}, fmt.Errorf("проверка секрета раунда: %w", err)
	}
	return revealState{network, bet, secret}, nil
}

func (opener Opener) checkOpening(ctx context.Context, network networkState, round *big.Int, commitment common.Hash) error {
	record, err := opener.store.OpenRoundTransaction(ctx, commitment)
	if err != nil {
		return fmt.Errorf("проверка открытия раунда: %w", err)
	}
	data, err := opener.contract.OpenRoundData(commitment)
	if err != nil {
		return err
	}
	tx, err := opener.restoreTransaction(network, record, data)
	if err != nil {
		return err
	}
	receipt, err := readReceipt(ctx, opener.client, tx.Hash())
	if err != nil {
		return err
	}
	if receipt == nil || !opener.contract.MatchesOpening(receipt, round, commitment) || receipt.BlockNumber.Cmp(network.block) > 0 {
		return errors.New("квитанция не подтверждает открытие этого раунда")
	}
	return opener.checkHeader(ctx, receipt.BlockNumber, receipt.BlockHash)
}

func (opener Opener) checkHeader(ctx context.Context, number *big.Int, hash common.Hash) error {
	header, err := opener.client.HeaderByNumber(ctx, number)
	if err != nil {
		return casino.ReadError(ctx, "проверка блока раунда", err)
	}
	if header == nil || header.Number == nil || header.Number.Cmp(number) != 0 || header.Hash() != hash {
		return errors.New("блок раунда изменился")
	}
	return nil
}

func (opener Opener) checkActive(ctx context.Context, state revealState) error {
	if state.bet.Status != casino.BetActive {
		return errors.New("для раскрытия нужна активная ставка")
	}
	if state.bet.Deadline.Cmp(new(big.Int).SetUint64(state.network.timestamp)) < 0 {
		return errors.New("срок раскрытия истёк")
	}
	return opener.checkLatest(ctx, state.network)
}

func (opener Opener) checkLatest(ctx context.Context, network networkState) error {
	head, err := opener.client.HeaderByNumber(ctx, nil)
	if err != nil {
		return casino.ReadError(ctx, "проверка последнего блока перед раскрытием", err)
	}
	if head == nil || head.Number == nil || !head.Number.IsUint64() {
		return errors.New("неверный последний блок")
	}
	if head.Number.Cmp(network.block) > 0 {
		return ErrQueueChanged
	}
	if head.Number.Cmp(network.block) != 0 || head.Hash() != network.blockHash {
		return errors.New("последний блок изменился, повторите проверку ставки")
	}
	return nil
}

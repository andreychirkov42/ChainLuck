package rounds

import (
	"context"
	"errors"
	"math/big"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/andreychirkov42/ChainLuck/backend/internal/config"
	"github.com/andreychirkov42/ChainLuck/backend/internal/storage"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

type ProcessResult struct {
	Action  string
	RoundID *big.Int
	TxHash  common.Hash
}

func (opener Opener) Process(ctx context.Context, poolSize int, gasLimit uint64) (ProcessResult, error) {
	if err := ctx.Err(); err != nil {
		return ProcessResult{}, err
	}
	if poolSize < 1 || poolSize > config.MaxPoolSize || gasLimit < config.MinRevealGas || gasLimit > config.MaxRevealGas {
		return ProcessResult{}, errors.New("неверные настройки рабочего процесса")
	}
	network, err := opener.workerNetwork(ctx)
	if err != nil {
		return ProcessResult{}, err
	}
	pool, err := opener.store.RoundPool(ctx)
	if err != nil {
		return ProcessResult{}, err
	}
	if result, hasRecovery, err := opener.recoverWorker(ctx, network, pool, gasLimit); err != nil || hasRecovery {
		return result, err
	}
	events, err := pendingBets(ctx, opener.client, opener.store, opener.address, &network)
	if err != nil {
		return ProcessResult{}, err
	}
	if len(events) > 0 {
		return opener.revealWorkerRound(ctx, events[0].RoundID, gasLimit)
	}
	if err := opener.validatePool(ctx, network, pool.Available); err != nil {
		return ProcessResult{}, err
	}
	if len(pool.Available) >= poolSize {
		return ProcessResult{Action: "idle"}, nil
	}
	return opener.fillWorkerPool(ctx)
}

func (opener Opener) workerNetwork(ctx context.Context) (networkState, error) {
	network, err := opener.network(ctx)
	if err != nil {
		return networkState{}, err
	}
	state, err := opener.contract.State(ctx, network.block)
	if err != nil {
		return networkState{}, err
	}
	if state.Croupier != crypto.PubkeyToAddress(opener.key.PublicKey) {
		return networkState{}, errors.New("ключ не соответствует адресу крупье в контракте")
	}
	cursor, err := opener.store.EventCursor(ctx)
	if err != nil {
		return networkState{}, err
	}
	if cursor.Address != opener.address || cursor.Genesis != network.genesis {
		return networkState{}, errors.New("база относится к другой сети или контракту")
	}
	if cursor.BlockNumber < network.block.Uint64() {
		return networkState{}, ErrQueueChanged
	}
	if cursor.BlockNumber != network.block.Uint64() || cursor.BlockHash != network.blockHash {
		return networkState{}, errors.New("позиция базы не совпадает с текущим блоком")
	}
	return network, nil
}

func (opener Opener) pendingReveal(ctx context.Context, network networkState, event casino.Event) (bool, error) {
	record, err := opener.store.RevealTransaction(ctx, event.Commitment)
	if err != nil {
		return false, err
	}
	secret, err := opener.store.Secret(ctx, event.Commitment)
	if err != nil {
		return false, err
	}
	data, err := opener.contract.RevealData(event.RoundID, secret)
	if err != nil {
		return false, err
	}
	tx, err := opener.restoreTransaction(network, record, data)
	if err != nil {
		return false, err
	}
	receipt, err := readReceipt(ctx, opener.client, tx.Hash())
	if err != nil {
		return false, err
	}
	if receipt == nil {
		return true, nil
	}
	if receipt.BlockNumber.Cmp(network.block) > 0 {
		return false, ErrQueueChanged
	}
	bet, err := opener.contract.Bet(ctx, event.RoundID, network.block)
	if err != nil {
		return false, err
	}
	if bet.Status != casino.BetSettled {
		return false, errors.New("подтверждённое раскрытие не совпадает с состоянием ставки")
	}
	return false, opener.checkHeader(ctx, receipt.BlockNumber, receipt.BlockHash)
}

func (opener Opener) validatePool(ctx context.Context, network networkState, events []casino.Event) error {
	for _, event := range events {
		bet, err := opener.contract.Bet(ctx, event.RoundID, network.block)
		if err != nil {
			return err
		}
		if bet.Status != casino.BetNone || bet.Commitment != event.Commitment {
			return errors.New("свободный раунд не совпадает с контрактом")
		}
		if _, err := opener.store.Secret(ctx, event.Commitment); err != nil {
			return err
		}
	}
	return opener.checkLatest(ctx, network)
}

func (opener Opener) openWorkerRound(ctx context.Context, commitment common.Hash, action string) (ProcessResult, error) {
	hash, err := opener.Open(ctx, commitment)
	result := ProcessResult{Action: action, TxHash: hash}
	if err != nil {
		return result, err
	}
	return result, WaitReceipt(ctx, opener.client, hash)
}

func (opener Opener) revealWorkerRound(ctx context.Context, round *big.Int, gasLimit uint64) (ProcessResult, error) {
	hash, err := opener.Reveal(ctx, round, gasLimit)
	result := ProcessResult{Action: "revealed", RoundID: new(big.Int).Set(round), TxHash: hash}
	if err != nil {
		return result, err
	}
	return result, WaitReceipt(ctx, opener.client, hash)
}

func (opener Opener) fillWorkerPool(ctx context.Context) (ProcessResult, error) {
	if _, err := opener.store.PrepareSecrets(ctx, 1); err != nil {
		return ProcessResult{}, err
	}
	hashes, err := opener.store.Hashes(ctx)
	if err != nil {
		return ProcessResult{}, err
	}
	if len(hashes) == 0 {
		return ProcessResult{}, errors.New("нет свободного секрета для открытия")
	}
	return opener.openWorkerRound(ctx, hashes[0], "opened")
}

func (opener Opener) recoverWorker(ctx context.Context, network networkState, pool storage.RoundPool, gasLimit uint64) (ProcessResult, bool, error) {
	var opening common.Hash
	var round *big.Int
	var lowest uint64
	hasRecovery := false
	if len(pool.Pending) > 0 {
		record, err := opener.store.OpenRoundTransaction(ctx, pool.Pending[0])
		if err != nil {
			return ProcessResult{}, false, err
		}
		opening, lowest, hasRecovery = pool.Pending[0], record.Nonce, true
	}
	for _, event := range pool.Reveals {
		isPending, err := opener.pendingReveal(ctx, network, event)
		if err != nil {
			return ProcessResult{}, false, err
		}
		if !isPending {
			continue
		}
		record, err := opener.store.RevealTransaction(ctx, event.Commitment)
		if err != nil {
			return ProcessResult{}, false, err
		}
		if !hasRecovery || record.Nonce < lowest {
			round, lowest, hasRecovery = event.RoundID, record.Nonce, true
		}
	}
	if !hasRecovery {
		return ProcessResult{}, false, nil
	}
	if round != nil {
		result, err := opener.revealWorkerRound(ctx, round, gasLimit)
		return result, true, err
	}
	result, err := opener.openWorkerRound(ctx, opening, "recovered")
	return result, true, err
}

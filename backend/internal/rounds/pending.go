package rounds

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math/big"
	"sort"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/andreychirkov42/ChainLuck/backend/internal/storage"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

type BetReader interface {
	casino.Caller
	HeaderByNumber(context.Context, *big.Int) (*types.Header, error)
}

var ErrQueueChanged = errors.New("последний блок изменился, повторите проверку ставки")

func (opener Opener) CheckQueue(ctx context.Context) ([]casino.Event, error) {
	network, err := opener.network(ctx)
	if err != nil {
		return nil, err
	}
	events, err := pendingBets(ctx, opener.client, opener.store, opener.address, &network)
	if err != nil {
		return nil, err
	}
	for _, event := range events {
		state, err := opener.revealStateAt(ctx, event.RoundID, network)
		if err != nil {
			return nil, fmt.Errorf("раунд %s: %w", event.RoundID, err)
		}
		if err := opener.checkActive(ctx, state); err != nil {
			return nil, fmt.Errorf("раунд %s: %w", event.RoundID, err)
		}
	}
	if err := opener.checkLatest(ctx, network); err != nil {
		return nil, err
	}
	return events, nil
}

func PendingBets(ctx context.Context, node BetReader, store *storage.Store, address common.Address) ([]casino.Event, error) {
	return pendingBets(ctx, node, store, address, nil)
}

func pendingBets(ctx context.Context, node BetReader, store *storage.Store, address common.Address, expected *networkState) ([]casino.Event, error) {
	contract, err := casino.New(node, address)
	if err != nil {
		return nil, err
	}
	cursor, err := store.EventCursor(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, fmt.Errorf("сначала выполните sync-events: %w", err)
	}
	if err != nil {
		return nil, err
	}
	if cursor.Address != address {
		return nil, errors.New("база событий относится к другому контракту")
	}
	if expected != nil && (cursor.Genesis != expected.genesis || !expected.block.IsUint64() ||
		cursor.BlockNumber != expected.block.Uint64() || cursor.BlockHash != expected.blockHash) {
		if expected.block.IsUint64() && cursor.Genesis == expected.genesis && cursor.BlockNumber < expected.block.Uint64() {
			return nil, ErrQueueChanged
		}
		return nil, errors.New("позиция событий не совпадает с блоком проверки, выполните sync-events")
	}
	header, err := syncedHeader(ctx, node, cursor)
	if err != nil {
		return nil, err
	}
	events, err := store.BetCandidates(ctx, cursor.BlockNumber, header.Time)
	if err != nil {
		return nil, err
	}
	pending, err := activeBets(ctx, contract, header.Number, events)
	if err != nil {
		return nil, err
	}
	if _, err := syncedHeader(ctx, node, cursor); err != nil {
		return nil, err
	}
	return pending, nil
}

func syncedHeader(ctx context.Context, node BetReader, cursor storage.EventCursor) (*types.Header, error) {
	genesis, err := node.HeaderByNumber(ctx, big.NewInt(0))
	if err != nil {
		return nil, casino.ReadError(ctx, "чтение первого блока", err)
	}
	if genesis == nil || genesis.Number == nil || genesis.Number.Sign() != 0 || genesis.Hash() != cursor.Genesis {
		return nil, errors.New("сеть не совпадает с базой событий")
	}
	head, err := node.HeaderByNumber(ctx, nil)
	if err != nil {
		return nil, casino.ReadError(ctx, "получение последнего блока", err)
	}
	if head == nil || head.Number == nil || !head.Number.IsUint64() {
		return nil, errors.New("неверный последний блок")
	}
	if head.Number.Uint64() < cursor.BlockNumber {
		return nil, errors.New("узел ещё не дошёл до сохранённого блока")
	}
	if head.Number.Uint64() > cursor.BlockNumber {
		return nil, ErrQueueChanged
	}
	if head.Hash() != cursor.BlockHash {
		return nil, errors.New("хеш сохранённого блока изменился")
	}
	return head, nil
}

func activeBets(ctx context.Context, contract casino.Casino, block *big.Int, events []casino.Event) ([]casino.Event, error) {
	pending := make([]casino.Event, 0, len(events))
	seen := make(map[common.Hash]bool)
	for _, event := range events {
		id := common.BigToHash(event.RoundID)
		if seen[id] {
			return nil, fmt.Errorf("повторная ставка в раунде %s", event.RoundID)
		}
		seen[id] = true
		bet, err := contract.Bet(ctx, event.RoundID, block)
		if err != nil {
			return nil, err
		}
		if bet.Status == casino.BetNone || bet.Player != event.Player || bet.Amount.Cmp(event.Amount) != 0 ||
			bet.PlayerSeed != event.PlayerSeed || bet.Deadline.Cmp(event.Deadline) != 0 || bet.Game != event.Game || bet.Choice != event.Choice {
			return nil, fmt.Errorf("данные ставки не совпадают с контрактом в раунде %s", event.RoundID)
		}
		if bet.Status == casino.BetActive {
			event.Commitment = bet.Commitment
			pending = append(pending, event)
		}
	}
	sort.SliceStable(pending, func(i, j int) bool { return pending[i].Deadline.Cmp(pending[j].Deadline) < 0 })
	return pending, nil
}

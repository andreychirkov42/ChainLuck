package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/andreychirkov42/ChainLuck/backend/internal/storage"
	"github.com/ethereum/go-ethereum/common"
)

type StoreReader interface {
	CursorReader
	BetHistory(context.Context, storage.BetQuery) (storage.BetPage, error)
	Statistics(context.Context, storage.StatsQuery) (storage.Statistics, error)
}

type betItem struct {
	RoundID            string  `json:"round_id"`
	Player             string  `json:"player"`
	AmountWei          string  `json:"amount_wei"`
	PlayerSeed         string  `json:"player_seed"`
	Deadline           string  `json:"deadline"`
	BlockNumber        uint64  `json:"block_number"`
	BlockHash          string  `json:"block_hash"`
	TxHash             string  `json:"tx_hash"`
	LogIndex           uint    `json:"log_index"`
	Game               uint8   `json:"game"`
	Choice             uint8   `json:"choice"`
	Status             string  `json:"status"`
	PayoutWei          *string `json:"payout_wei,omitempty"`
	RefundWei          *string `json:"refund_wei,omitempty"`
	Result             *uint8  `json:"result,omitempty"`
	Secret             *string `json:"secret,omitempty"`
	Commitment         string  `json:"commitment,omitempty"`
	CommitmentVerified bool    `json:"commitment_verified,omitempty"`
	SettlementTxHash   string  `json:"settlement_tx_hash,omitempty"`
}
type betsResponse struct {
	Bets      []betItem `json:"bets"`
	ToBlock   uint64    `json:"to_block"`
	Limit     int       `json:"limit"`
	Offset    int       `json:"offset"`
	HasMore   bool      `json:"has_more"`
	Truncated bool      `json:"truncated"`
}
type apiError struct {
	Error string `json:"error"`
}

func betsHandler(node BlockReader, store StoreReader, address common.Address, limit *healthLimit) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if !limit.allow(time.Now()) {
			w.Header().Set("Retry-After", "1")
			writeJSON(w, http.StatusTooManyRequests, apiError{Error: "слишком много запросов"})
			return
		}
		query, err := parseBetQuery(r.URL.RawQuery)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, apiError{Error: err.Error()})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), healthTimeout)
		defer cancel()
		result, err := loadBets(ctx, node, store, address, query)
		if errors.Is(err, storage.ErrHistoryBlock) {
			writeJSON(w, http.StatusBadRequest, apiError{Error: err.Error()})
			return
		}
		if err != nil {
			slog.Error("чтение истории ставок", "err", err)
			writeJSON(w, http.StatusServiceUnavailable, apiError{Error: "история ставок временно недоступна"})
			return
		}
		writeJSON(w, http.StatusOK, result)
	}
}

func loadBets(ctx context.Context, node BlockReader, store StoreReader, address common.Address, request betRequest) (betsResponse, error) {
	health, err := readHealth(ctx, node, store, address)
	if err != nil {
		return betsResponse{}, err
	}
	if health.LastBlock == nil {
		return betsResponse{}, errors.New("события ещё не синхронизированы")
	}
	query := request.BetQuery
	if request.hasThrough {
		if query.Through > *health.LastBlock {
			return betsResponse{}, storage.ErrHistoryBlock
		}
	} else {
		query.Through = *health.LastBlock
	}
	page, err := store.BetHistory(ctx, query)
	if err != nil {
		return betsResponse{}, err
	}
	return betsResponse{Bets: publicBets(page.Bets, page.Outcomes), ToBlock: query.Through, Limit: query.Limit, Offset: query.Offset, HasMore: page.HasMore, Truncated: page.Truncated}, nil
}

func publicBets(events []casino.Event, outcomes map[string]storage.BetOutcome) []betItem {
	items := make([]betItem, 0, len(events))
	for _, event := range events {
		item := betItem{RoundID: event.RoundID.String(), Player: event.Player.Hex(), AmountWei: event.Amount.String(),
			PlayerSeed: event.PlayerSeed.Hex(), Deadline: event.Deadline.String(), BlockNumber: event.BlockNumber,
			BlockHash: event.BlockHash.Hex(), TxHash: event.TxHash.Hex(), LogIndex: event.LogIndex, Game: event.Game, Choice: event.Choice, Status: "active"}
		if outcome, ok := outcomes[event.RoundID.String()]; ok {
			item = completedBet(item, outcome)
		}
		items = append(items, item)
	}
	return items
}

func completedBet(item betItem, outcome storage.BetOutcome) betItem {
	item.Status, item.Result = outcome.Status, outcome.Result
	item.SettlementTxHash = outcome.TxHash.Hex()
	if outcome.Payout != nil {
		value := outcome.Payout.String()
		item.PayoutWei = &value
	}
	if outcome.Refund != nil {
		value := outcome.Refund.String()
		item.RefundWei = &value
	}
	if outcome.Secret != nil && outcome.CommitmentVerified {
		value := outcome.Secret.Hex()
		item.Secret = &value
		item.Commitment, item.CommitmentVerified = outcome.Commitment.Hex(), true
	}
	return item
}

package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"math/big"
	"net/http"
	"net/url"
	"time"

	"github.com/andreychirkov42/ChainLuck/backend/internal/storage"
	"github.com/ethereum/go-ethereum/common"
)

type statsResponse struct {
	ToBlock       uint64  `json:"to_block"`
	Bets          uint64  `json:"bets"`
	Settled       uint64  `json:"settled"`
	Wins          uint64  `json:"wins"`
	Refunded      uint64  `json:"refunded"`
	OpenRounds    uint64  `json:"open_rounds"`
	Unsettled     uint64  `json:"unsettled"`
	TurnoverWei   string  `json:"turnover_wei"`
	PayoutWei     string  `json:"payout_wei"`
	RefundWei     string  `json:"refund_wei"`
	DepositedWei  string  `json:"deposited_wei"`
	WithdrawnWei  string  `json:"withdrawn_wei"`
	BankFundedWei string  `json:"bank_funded_wei"`
	WinRateBPS    *uint64 `json:"win_rate_bps"`
}

func statsHandler(node BlockReader, store StoreReader, address common.Address, limit *healthLimit) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if !limit.allow(time.Now()) {
			w.Header().Set("Retry-After", "1")
			writeJSON(w, http.StatusTooManyRequests, apiError{Error: "слишком много запросов"})
			return
		}
		player, err := statsPlayer(r.URL.RawQuery)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, apiError{Error: err.Error()})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), healthTimeout)
		defer cancel()
		result, err := loadStats(ctx, node, store, address, player)
		if err != nil {
			slog.Error("чтение статистики", "err", err)
			writeJSON(w, http.StatusServiceUnavailable, apiError{Error: "статистика временно недоступна"})
			return
		}
		writeJSON(w, http.StatusOK, result)
	}
}

func statsPlayer(raw string) (common.Address, error) {
	values, err := url.ParseQuery(raw)
	if err != nil {
		return common.Address{}, errBetQuery
	}
	if len(values) == 0 {
		return common.Address{}, nil
	}
	if len(values) != 1 || len(values["player"]) != 1 {
		return common.Address{}, errBetQuery
	}
	query, err := parseBetQuery(raw)
	return query.Player, err
}

func loadStats(ctx context.Context, node BlockReader, store StoreReader, address, player common.Address) (statsResponse, error) {
	health, err := readHealth(ctx, node, store, address)
	if err != nil {
		return statsResponse{}, err
	}
	if health.LastBlock == nil {
		return statsResponse{}, errors.New("события ещё не синхронизированы")
	}
	stats, err := store.Statistics(ctx, storage.StatsQuery{Through: *health.LastBlock, Player: player})
	if err != nil {
		return statsResponse{}, err
	}
	return publicStats(stats, *health.LastBlock), nil
}

func publicStats(stats storage.Statistics, through uint64) statsResponse {
	result := statsResponse{ToBlock: through, Bets: stats.Bets, Settled: stats.Settled, Wins: stats.Wins, Refunded: stats.Refunded, OpenRounds: stats.OpenRounds, Unsettled: stats.Unsettled,
		TurnoverWei: stats.Turnover.String(), PayoutWei: stats.Payouts.String(), RefundWei: stats.Refunds.String(), DepositedWei: stats.Deposited.String(), WithdrawnWei: stats.Withdrawn.String(), BankFundedWei: stats.BankFunded.String()}
	if stats.Settled != 0 {
		const basisPoints = 10000
		value := new(big.Int).Mul(new(big.Int).SetUint64(stats.Wins), big.NewInt(basisPoints))
		value.Div(value, new(big.Int).SetUint64(stats.Settled))
		rate := value.Uint64()
		result.WinRateBPS = &rate
	}
	return result
}

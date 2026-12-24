package httpapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"time"

	"github.com/andreychirkov42/ChainLuck/backend/internal/storage"
	"github.com/ethereum/go-ethereum/common"
)

type PoolReader interface {
	RoundPool(context.Context) (storage.RoundPool, error)
}
type roundItem struct {
	RoundID     string `json:"round_id"`
	Commitment  string `json:"commitment"`
	BlockNumber uint64 `json:"block_number"`
}
type roundsResponse struct {
	Rounds  []roundItem `json:"rounds"`
	ToBlock uint64      `json:"to_block"`
	HasMore bool        `json:"has_more"`
}

func roundsHandler(node BlockReader, store StoreReader, address common.Address, limit *healthLimit) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if !limit.allow(time.Now()) {
			w.Header().Set("Retry-After", "1")
			writeJSON(w, http.StatusTooManyRequests, apiError{Error: "слишком много запросов"})
			return
		}
		if r.URL.RawQuery != "" {
			writeJSON(w, http.StatusBadRequest, apiError{Error: "параметры запроса не поддерживаются"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), healthTimeout)
		defer cancel()
		result, err := loadRounds(ctx, node, store, address)
		if err != nil {
			slog.Error("чтение свободных раундов", "err", err)
			writeJSON(w, http.StatusServiceUnavailable, apiError{Error: "свободные раунды временно недоступны"})
			return
		}
		writeJSON(w, http.StatusOK, result)
	}
}

func loadRounds(ctx context.Context, node BlockReader, store StoreReader, address common.Address) (roundsResponse, error) {
	health, err := readHealth(ctx, node, store, address)
	if err != nil {
		return roundsResponse{}, err
	}
	if health.Status != "ok" || health.LastBlock == nil {
		return roundsResponse{}, errors.New("синхронизация не завершена")
	}
	reader, ok := store.(PoolReader)
	if !ok {
		return roundsResponse{}, errors.New("чтение пула недоступно")
	}
	cursor, err := store.EventCursor(ctx)
	if err != nil {
		return roundsResponse{}, err
	}
	if cursor.BlockNumber != *health.LastBlock || cursor.Address != address {
		return roundsResponse{}, errors.New("позиция базы изменилась во время проверки")
	}
	pool, err := reader.RoundPool(ctx)
	if err != nil {
		return roundsResponse{}, err
	}
	after, err := store.EventCursor(ctx)
	if err != nil {
		return roundsResponse{}, err
	}
	if after != cursor {
		return roundsResponse{}, errors.New("позиция базы изменилась во время чтения пула")
	}
	result := roundsResponse{Rounds: make([]roundItem, 0), ToBlock: *health.LastBlock}
	for _, event := range pool.Available {
		if event.BlockNumber > result.ToBlock {
			continue
		}
		if len(result.Rounds) == storage.MaxBetLimit {
			result.HasMore = true
			break
		}
		result.Rounds = append(result.Rounds, roundItem{RoundID: event.RoundID.String(), Commitment: event.Commitment.Hex(), BlockNumber: event.BlockNumber})
	}
	return result, nil
}

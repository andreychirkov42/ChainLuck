package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"math/big"
	"net/http"
	"sync"
	"time"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/andreychirkov42/ChainLuck/backend/internal/storage"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

const healthTimeout = 5 * time.Second
const maxHealthRequests = 20

type BlockReader interface {
	HeaderByNumber(context.Context, *big.Int) (*types.Header, error)
}
type CursorReader interface {
	EventCursor(context.Context) (storage.EventCursor, error)
}
type healthResponse struct {
	Status    string  `json:"status"`
	LastBlock *uint64 `json:"last_block"`
	NodeBlock *uint64 `json:"node_block"`
}
type healthLimit struct {
	mu    sync.Mutex
	start time.Time
	count int
}

func (l *healthLimit) allow(now time.Time) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if now.Sub(l.start) >= time.Second {
		l.start = now
		l.count = 0
	}
	if l.count >= maxHealthRequests {
		return false
	}
	l.count++
	return true
}

func NewHandler(node BlockReader, store StoreReader, address common.Address) http.Handler {
	mux := http.NewServeMux()
	limit := new(healthLimit)
	mux.HandleFunc("GET /api/stats", statsHandler(node, store, address, limit))
	mux.HandleFunc("GET /api/rounds", roundsHandler(node, store, address, limit))
	mux.HandleFunc("GET /api/bets", betsHandler(node, store, address, limit))
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if !limit.allow(time.Now()) {
			w.Header().Set("Retry-After", "1")
			writeJSON(w, http.StatusTooManyRequests, healthResponse{Status: "rate_limited"})
			return
		}
		ctx, cancel := context.WithTimeout(r.Context(), healthTimeout)
		defer cancel()
		result, err := readHealth(ctx, node, store, address)
		if err != nil {
			slog.Error("проверка состояния сервиса", "err", err)
			result = healthResponse{Status: "unavailable"}
		}
		code := http.StatusServiceUnavailable
		if result.Status == "ok" {
			code = http.StatusOK
		}
		writeJSON(w, code, result)
	})
	return mux
}

func writeJSON(w http.ResponseWriter, code int, result any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	if err := json.NewEncoder(w).Encode(result); err != nil {
		slog.Error("запись ответа API", "err", err)
	}
}

func readHealth(ctx context.Context, node BlockReader, store CursorReader, address common.Address) (healthResponse, error) {
	head, err := readHeader(ctx, node, nil)
	if err != nil {
		return healthResponse{}, err
	}
	number := head.Number.Uint64()
	result := healthResponse{Status: "syncing", NodeBlock: &number}
	cursor, err := store.EventCursor(ctx)
	if errors.Is(err, sql.ErrNoRows) {
		return result, nil
	}
	if err != nil {
		return healthResponse{}, err
	}
	if cursor.Address != address || cursor.BlockNumber > number {
		return healthResponse{}, errors.New("позиция базы не соответствует контракту или узлу")
	}
	if cursor.BlockNumber == number && cursor.BlockHash != head.Hash() {
		return healthResponse{}, errors.New("хеш сохранённого блока изменился")
	}
	genesis, err := readHeader(ctx, node, big.NewInt(0))
	if err != nil {
		return healthResponse{}, err
	}
	if genesis.Hash() != cursor.Genesis {
		return healthResponse{}, errors.New("сеть не совпадает с базой событий")
	}
	saved, err := readHeader(ctx, node, new(big.Int).SetUint64(cursor.BlockNumber))
	if err != nil {
		return healthResponse{}, err
	}
	if saved.Hash() != cursor.BlockHash {
		return healthResponse{}, errors.New("хеш сохранённого блока изменился")
	}
	result.LastBlock = &cursor.BlockNumber
	latest, err := readHeader(ctx, node, nil)
	if err != nil {
		return healthResponse{}, err
	}
	if latest.Number.Cmp(head.Number) < 0 || latest.Number.Cmp(head.Number) == 0 && latest.Hash() != head.Hash() {
		return healthResponse{}, errors.New("цепочка изменилась во время проверки")
	}
	updated := latest.Number.Uint64()
	result.NodeBlock = &updated
	if cursor.BlockNumber == updated {
		result.Status = "ok"
	}
	return result, nil
}

func readHeader(ctx context.Context, node BlockReader, number *big.Int) (*types.Header, error) {
	header, err := node.HeaderByNumber(ctx, number)
	if err != nil {
		return nil, casino.ReadError(ctx, "чтение блока для состояния сервиса", err)
	}
	if header == nil || header.Number == nil || !header.Number.IsUint64() || number != nil && header.Number.Cmp(number) != 0 {
		return nil, errors.New("узел вернул неверный заголовок блока")
	}
	return header, nil
}

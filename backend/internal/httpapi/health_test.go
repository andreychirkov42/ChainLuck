package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/andreychirkov42/ChainLuck/backend/internal/storage"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

type healthNode struct {
	headers map[uint64]*types.Header
	head    uint64
	err     error
	latest  *types.Header
}

func (n healthNode) HeaderByNumber(_ context.Context, number *big.Int) (*types.Header, error) {
	if n.err != nil {
		return nil, n.err
	}
	if number == nil {
		if n.latest != nil {
			return n.latest, nil
		}
		return n.headers[n.head], nil
	}
	return n.headers[number.Uint64()], nil
}

type healthStore struct {
	cursor storage.EventCursor
	err    error
}

func (s healthStore) EventCursor(context.Context) (storage.EventCursor, error) {
	return s.cursor, s.err
}

func (s healthStore) BetHistory(context.Context, storage.BetQuery) (storage.BetPage, error) {
	return storage.BetPage{}, errors.New("unexpected history query")
}

func (s healthStore) Statistics(context.Context, storage.StatsQuery) (storage.Statistics, error) {
	return storage.Statistics{}, errors.New("unexpected statistics query")
}

func TestHealthReportsSyncPositionAndHidesInternalErrors(t *testing.T) {
	for _, name := range []string{"ready", "lag", "empty", "rpc", "database", "address", "genesis", "replaced", "ahead", "nil", "different snapshots"} {
		t.Run(name, func(t *testing.T) {
			headers := map[uint64]*types.Header{0: {Number: big.NewInt(0)}, 1: {Number: big.NewInt(1)}, 2: {Number: big.NewInt(2)}}
			n := healthNode{headers: headers, head: 1}
			address := common.Address{1}
			s := healthStore{cursor: storage.EventCursor{Genesis: headers[0].Hash(), Address: address, BlockNumber: 1, BlockHash: headers[1].Hash()}}
			code, status := http.StatusServiceUnavailable, "unavailable"
			switch name {
			case "ready":
				code, status = http.StatusOK, "ok"
			case "lag":
				n.head = 2
				status = "syncing"
			case "empty":
				s.err = sql.ErrNoRows
				status = "syncing"
			case "rpc":
				n.err = errors.New("private-token")
			case "database":
				s.err = errors.New("private-token")
			case "address":
				s.cursor.Address = common.Address{2}
			case "genesis":
				s.cursor.Genesis = common.Hash{9}
			case "replaced":
				s.cursor.BlockHash = common.Hash{9}
			case "ahead":
				n.head = 0
			case "nil":
				headers[1] = nil
			case "different snapshots":
				n.latest = headers[1]
				headers[1] = &types.Header{Number: big.NewInt(1), Time: 2}
				s.cursor.BlockHash = headers[1].Hash()
			}
			out := httptest.NewRecorder()
			NewHandler(n, s, address).ServeHTTP(out, httptest.NewRequest(http.MethodGet, "/api/health", nil))
			assertHealthResponse(t, out, code, status, name)
		})
	}
}

func TestHealthRejectsWrongMethodAndUnknownRoute(t *testing.T) {
	for _, item := range []struct {
		method, path string
		code         int
	}{{"POST", "/api/health", 405}, {"GET", "/api/unknown", 404}} {
		out := httptest.NewRecorder()
		NewHandler(healthNode{}, healthStore{}, common.Address{1}).ServeHTTP(out, httptest.NewRequest(item.method, item.path, nil))
		if out.Code != item.code {
			t.Fatalf("code=%d", out.Code)
		}
	}
}

func TestHealthRateLimitResets(t *testing.T) {
	limit := new(healthLimit)
	now := time.Now()
	for range maxHealthRequests {
		if !limit.allow(now) {
			t.Fatal("request rejected too early")
		}
	}
	if limit.allow(now) {
		t.Fatal("limit not applied")
	}
	if !limit.allow(now.Add(time.Second)) {
		t.Fatal("limit not reset")
	}
}

func TestHealthReturnsJSONWhenRateLimited(t *testing.T) {
	handler := NewHandler(healthNode{headers: map[uint64]*types.Header{0: {Number: big.NewInt(0)}}}, healthStore{err: sql.ErrNoRows}, common.Address{1})
	var out *httptest.ResponseRecorder
	for range maxHealthRequests + 1 {
		out = httptest.NewRecorder()
		handler.ServeHTTP(out, httptest.NewRequest("GET", "/api/health", nil))
	}
	if out.Code != http.StatusTooManyRequests || !strings.Contains(out.Body.String(), "rate_limited") || out.Header().Get("Retry-After") != "1" {
		t.Fatalf("code=%d body=%s", out.Code, out.Body.String())
	}
}

func assertHealthResponse(t *testing.T, out *httptest.ResponseRecorder, code int, status, name string) {
	t.Helper()
	var body struct {
		Status    string
		LastBlock *uint64 `json:"last_block"`
		NodeBlock *uint64 `json:"node_block"`
	}
	if err := json.Unmarshal(out.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if out.Code != code || body.Status != status || strings.Contains(out.Body.String(), "private-token") {
		t.Fatalf("code=%d body=%s", out.Code, out.Body.String())
	}
	if name == "ready" && (body.LastBlock == nil || *body.LastBlock != 1 || body.NodeBlock == nil || *body.NodeBlock != 1) {
		t.Fatal("missing blocks")
	}
	if name == "empty" && body.LastBlock != nil {
		t.Fatal("empty database reported as scanned")
	}
	if out.Header().Get("Content-Type") != "application/json" || out.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("wrong headers")
	}
}

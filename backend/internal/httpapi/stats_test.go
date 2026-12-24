package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"math/big"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/andreychirkov42/ChainLuck/backend/internal/storage"
	"github.com/ethereum/go-ethereum/common"
)

type statsTestStore struct {
	*betTestStore
	stats    storage.Statistics
	query    storage.StatsQuery
	statsErr error
	pool     storage.RoundPool
	poolErr  error
}

func (s *statsTestStore) Statistics(_ context.Context, query storage.StatsQuery) (storage.Statistics, error) {
	s.query = query
	return s.stats, s.statsErr
}
func (s *statsTestStore) RoundPool(context.Context) (storage.RoundPool, error) {
	return s.pool, s.poolErr
}

func statsFixture() (healthNode, *statsTestStore, common.Address) {
	n, s, address := betAPIFixture()
	stats := storage.Statistics{Bets: 2, Settled: 1, Wins: 1, Refunded: 1, Turnover: big.NewInt(200), Payouts: big.NewInt(200), Refunds: big.NewInt(100), Deposited: big.NewInt(500), Withdrawn: big.NewInt(300), BankFunded: big.NewInt(1000)}
	return n, &statsTestStore{betTestStore: s, stats: stats, pool: storage.RoundPool{Available: []casino.Event{{RoundID: big.NewInt(2), Commitment: common.Hash{2}, BlockNumber: 1}}}}, address
}

func TestStatsAPIReportsFinancialAmountsAndPlayerFilter(t *testing.T) {
	n, s, address := statsFixture()
	out := httptest.NewRecorder()
	NewHandler(n, s, address).ServeHTTP(out, httptest.NewRequest("GET", "/api/stats?player="+common.Address{2}.Hex(), nil))
	var body statsResponse
	if err := json.Unmarshal(out.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if out.Code != 200 || body.Bets != 2 || body.PayoutWei != "200" || body.DepositedWei != "500" || body.WithdrawnWei != "300" || body.BankFundedWei != "1000" || body.WinRateBPS == nil || *body.WinRateBPS != 10000 || s.query.Player != (common.Address{2}) {
		t.Fatalf("body=%s query=%+v", out.Body.String(), s.query)
	}
}

func TestStatsAPIRejectsParametersAndHidesDatabaseError(t *testing.T) {
	for _, query := range []string{"player=bad", "limit=2", "player=bad&player=bad", "player=%zz"} {
		n, s, address := statsFixture()
		out := httptest.NewRecorder()
		NewHandler(n, s, address).ServeHTTP(out, httptest.NewRequest("GET", "/api/stats?"+query, nil))
		if out.Code != 400 {
			t.Fatalf("code=%d", out.Code)
		}
	}
	n, s, address := statsFixture()
	s.statsErr = errors.New("private-token")
	out := httptest.NewRecorder()
	NewHandler(n, s, address).ServeHTTP(out, httptest.NewRequest("GET", "/api/stats", nil))
	if out.Code != 503 || strings.Contains(out.Body.String(), "private-token") {
		t.Fatalf("body=%s", out.Body.String())
	}
	s.statsErr = nil
	s.stats.Settled = 0
	if publicStats(s.stats, 1).WinRateBPS != nil {
		t.Fatal("undefined win ratio is not null")
	}
}

func TestRoundsAPIExposesPublicFreeRoundsAndRejectsLag(t *testing.T) {
	n, s, address := statsFixture()
	out := httptest.NewRecorder()
	NewHandler(n, s, address).ServeHTTP(out, httptest.NewRequest("GET", "/api/rounds", nil))
	if out.Code != 200 || !strings.Contains(out.Body.String(), "\"round_id\":\"2\"") || strings.Contains(out.Body.String(), "secret") {
		t.Fatalf("body=%s", out.Body.String())
	}
	n.head = 0
	out = httptest.NewRecorder()
	NewHandler(n, s, address).ServeHTTP(out, httptest.NewRequest("GET", "/api/rounds", nil))
	if out.Code != 503 {
		t.Fatalf("code=%d", out.Code)
	}
}

func TestRoundsAPIEnforcesLimitAndRejectsInvalidQuery(t *testing.T) {
	n, s, address := statsFixture()
	s.pool.Available = nil
	for i := range storage.MaxBetLimit + 1 {
		s.pool.Available = append(s.pool.Available, casino.Event{RoundID: big.NewInt(int64(i) + 1), Commitment: common.Hash{2}, BlockNumber: 1})
	}
	out := httptest.NewRecorder()
	NewHandler(n, s, address).ServeHTTP(out, httptest.NewRequest("GET", "/api/rounds", nil))
	var body roundsResponse
	if err := json.Unmarshal(out.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if out.Code != 200 || len(body.Rounds) != storage.MaxBetLimit || !body.HasMore {
		t.Fatalf("body=%s", out.Body.String())
	}
	out = httptest.NewRecorder()
	NewHandler(n, s, address).ServeHTTP(out, httptest.NewRequest("GET", "/api/rounds?limit=1", nil))
	if out.Code != 400 {
		t.Fatalf("code=%d", out.Code)
	}
}

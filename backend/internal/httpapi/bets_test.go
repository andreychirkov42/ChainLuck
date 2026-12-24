package httpapi

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math/big"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/andreychirkov42/ChainLuck/backend/internal/storage"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

type betTestStore struct {
	healthStore
	page       storage.BetPage
	historyErr error
	received   storage.BetQuery
	calls      int
}

func (s *betTestStore) BetHistory(_ context.Context, query storage.BetQuery) (storage.BetPage, error) {
	s.calls++
	s.received = query
	return s.page, s.historyErr
}

func betAPIFixture() (healthNode, *betTestStore, common.Address) {
	headers := map[uint64]*types.Header{0: {Number: big.NewInt(0)}, 1: {Number: big.NewInt(1)}}
	address := common.Address{1}
	store := &betTestStore{healthStore: healthStore{cursor: storage.EventCursor{
		Genesis: headers[0].Hash(), Address: address, BlockNumber: 1, BlockHash: headers[1].Hash()}},
		page: storage.BetPage{Bets: []casino.Event{{Name: "BetPlaced", RoundID: new(big.Int).Lsh(big.NewInt(1), 200),
			Player: common.Address{2}, Amount: new(big.Int).Lsh(big.NewInt(1), 200), Deadline: big.NewInt(301), PlayerSeed: common.Hash{4},
			BlockNumber: 1, BlockHash: headers[1].Hash(), TxHash: common.Hash{3}}}}}
	return healthNode{headers: headers, head: 1}, store, address
}

func TestBetsAPIValidatesQueryBeforeContactingNode(t *testing.T) {
	player := common.Address{2}.Hex()
	for _, query := range []string{"", "player=bad", "player=" + player + "&limit=0", "player=" + player + "&limit=101",
		"player=" + player + "&offset=-1", "player=" + player + "&to_block=18446744073709551615",
		"player=" + player + "&player=" + player, "player=" + player + "&unexpected=1", "player=" + player + "&limit=", "player=%zz"} {
		n, s, address := betAPIFixture()
		n.err = errors.New("private-token")
		out := httptest.NewRecorder()
		NewHandler(n, s, address).ServeHTTP(out, httptest.NewRequest("GET", "/api/bets?"+query, nil))
		if out.Code != 400 || s.calls != 0 || strings.Contains(out.Body.String(), "private-token") {
			t.Fatalf("code=%d body=%s", out.Code, out.Body.String())
		}
	}
}

func TestBetsAPIReturnsOnlyPublicFieldsAndDecimalStrings(t *testing.T) {
	n, s, address := betAPIFixture()
	out := httptest.NewRecorder()
	NewHandler(n, s, address).ServeHTTP(out, httptest.NewRequest("GET", "/api/bets?player="+common.Address{2}.Hex()+"&limit=2&offset=1&to_block=1", nil))
	var body struct {
		Bets          []map[string]any
		ToBlock       uint64 `json:"to_block"`
		Limit, Offset int
	}
	if err := json.Unmarshal(out.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if out.Code != 200 || len(body.Bets) != 1 || body.ToBlock != 1 || body.Limit != 2 || body.Offset != 1 {
		t.Fatalf("body=%s", out.Body.String())
	}
	if body.Bets[0]["amount_wei"] != new(big.Int).Lsh(big.NewInt(1), 200).String() {
		t.Fatal("lost precision")
	}
	for _, field := range []string{"secret", "win", "raw_tx", "commitment"} {
		if _, ok := body.Bets[0][field]; ok {
			t.Fatalf("unexpected %s", field)
		}
	}
	if s.received.Player != (common.Address{2}) || s.received.Through != 1 || s.received.Limit != 2 || s.received.Offset != 1 {
		t.Fatalf("query=%v", s.received)
	}
}

func TestBetsAPIReportsEmptyHistoryAndUnavailableStorage(t *testing.T) {
	for _, name := range []string{"empty", "db", "rpc", "future", "unsynced"} {
		n, s, address := betAPIFixture()
		code := 200
		switch name {
		case "empty":
			s.page = storage.BetPage{}
		case "db":
			s.historyErr = errors.New("private-token")
			code = 503
		case "rpc":
			n.err = errors.New("private-token")
			code = 503
		case "future":
			code = 400
		case "unsynced":
			s.err = sql.ErrNoRows
			code = 503
		}
		query := "player=" + common.Address{2}.Hex()
		if name == "future" {
			query += "&to_block=2"
		}
		out := httptest.NewRecorder()
		NewHandler(n, s, address).ServeHTTP(out, httptest.NewRequest("GET", "/api/bets?"+query, nil))
		if out.Code != code || strings.Contains(out.Body.String(), "private-token") {
			t.Fatalf("code=%d body=%s", out.Code, out.Body.String())
		}
		if name == "empty" && !strings.Contains(out.Body.String(), "\"bets\":[]") {
			t.Fatalf("body=%s", out.Body.String())
		}
	}
}

func TestBetsAPIIncludesOnlyPublishedVerifiedSecret(t *testing.T) {
	for _, name := range []string{"active", "settled", "unverified", "refunded"} {
		n, s, address := betAPIFixture()
		id := s.page.Bets[0].RoundID.String()
		secret := common.Hash{7}
		outcome := storage.BetOutcome{Status: "settled", Payout: big.NewInt(200), Secret: &secret, Commitment: common.Hash{3}, CommitmentVerified: true, TxHash: common.Hash{9}}
		status := "settled"
		switch name {
		case "active":
			status = "active"
		case "unverified":
			outcome.CommitmentVerified = false
		case "refunded":
			status = "refunded"
			outcome = storage.BetOutcome{Status: status, Refund: big.NewInt(100), TxHash: common.Hash{9}}
		}
		if name != "active" {
			s.page.Outcomes = map[string]storage.BetOutcome{id: outcome}
		}
		out := httptest.NewRecorder()
		NewHandler(n, s, address).ServeHTTP(out, httptest.NewRequest("GET", "/api/bets?player="+common.Address{2}.Hex(), nil))
		var body struct{ Bets []map[string]any }
		if err := json.Unmarshal(out.Body.Bytes(), &body); err != nil {
			t.Fatal(err)
		}
		if out.Code != 200 || body.Bets[0]["status"] != status {
			t.Fatalf("body=%s", out.Body.String())
		}
		_, hasSecret := body.Bets[0]["secret"]
		if hasSecret != (name == "settled") {
			t.Fatalf("unexpected secret body=%s", out.Body.String())
		}
		if name == "settled" && body.Bets[0]["payout_wei"] != "200" {
			t.Fatal("missing payout")
		}
		if name == "refunded" && body.Bets[0]["refund_wei"] != "100" {
			t.Fatal("missing refund")
		}
	}
}

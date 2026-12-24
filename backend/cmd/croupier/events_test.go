package main

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

func TestEventsCommandReadsSelectedRangeWithoutKeyOrDatabase(t *testing.T) {
	var output bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&output, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	t.Setenv("RPC_URL", eventsTestNode(t, false))
	t.Setenv("CASINO_ADDRESS", "0x1111111111111111111111111111111111111111")
	t.Setenv("DB_PATH", ":memory:")
	t.Setenv("CROUPIER_PRIVATE_KEY", "")
	if err := runCommand([]string{"events", "2", "3"}); err != nil {
		t.Fatal(err)
	}
	for _, expected := range []string{"RoundOpened", "round=7", "block=2", "count=2", "from=2", "to=3",
		"BetPlaced", "amountWei=100", "deadline=1800000300", "playerSeed="} {
		if !strings.Contains(output.String(), expected) {
			t.Errorf("missing %q in %s", expected, output.String())
		}
	}
}

func TestEventsCommandRejectsInvalidRangeBeforeRPC(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
		t.Error("RPC called for invalid range")
	}))
	defer server.Close()
	t.Setenv("RPC_URL", server.URL)
	t.Setenv("CASINO_ADDRESS", "0x1111111111111111111111111111111111111111")
	for _, args := range [][]string{{"private-value", "3"}, {"-1", "3"}, {"+1", "3"}, {"0x1", "3"},
		{"2", "1"}, {"0", "1000"}, {"0", "18446744073709551616"}} {
		err := runCommand(append([]string{"events"}, args...))
		if err == nil || strings.Contains(err.Error(), "private-value") {
			t.Errorf("args=%v, error=%v", args, err)
		}
	}
}

func TestEventsCommandRejectsFutureBlock(t *testing.T) {
	t.Setenv("RPC_URL", eventsTestNode(t, true))
	t.Setenv("CASINO_ADDRESS", "0x1111111111111111111111111111111111111111")
	if err := runCommand([]string{"events", "0", "4"}); err == nil || !strings.Contains(err.Error(), "последнего блока") {
		t.Fatalf("error=%v, want future block error", err)
	}
}

func TestParseEventRangePreservesBlockFormatAndBoundaries(t *testing.T) {
	for _, tc := range []struct {
		from, to    string
		first, last uint64
	}{
		{"0", "0", 0, 0},
		{"0", "999", 0, 999},
		{"18446744073709551615", "18446744073709551615", ^uint64(0), ^uint64(0)},
	} {
		from, to, err := parseEventRange(tc.from, tc.to)
		if err != nil || from != tc.first || to != tc.last {
			t.Fatalf("range %s..%s: %d..%d, error=%v", tc.from, tc.to, from, to, err)
		}
	}
	for _, bounds := range [][2]string{{"00", "1"}, {"0", "01"}, {"+1", "2"}, {" 1", "2"},
		{"-1", "2"}, {"0x1", "2"}, {"0", "1000"}, {"2", "1"}, {"0", "18446744073709551616"}} {
		if _, _, err := parseEventRange(bounds[0], bounds[1]); err == nil {
			t.Fatalf("accepted range %v", bounds)
		}
	}
}

func eventsTestNode(t *testing.T, shouldRejectLogs bool) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			ID     json.RawMessage   `json:"id"`
			Method string            `json:"method"`
			Params []json.RawMessage `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		var result any
		switch request.Method {
		case "eth_blockNumber":
			result = "0x3"
		case "eth_getLogs":
			if shouldRejectLogs {
				t.Error("requested future logs")
			}
			result = eventsRPCResult(t, request.Params)
		default:
			t.Errorf("unexpected RPC: %s", request.Method)
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": request.ID, "result": result}); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func eventsRPCResult(t *testing.T, params []json.RawMessage) []types.Log {
	t.Helper()
	var query struct {
		FromBlock string   `json:"fromBlock"`
		ToBlock   string   `json:"toBlock"`
		Address   []string `json:"address"`
	}
	if len(params) != 1 {
		t.Fatal("expected one filter")
	}
	if err := json.Unmarshal(params[0], &query); err != nil {
		t.Fatal(err)
	}
	if query.FromBlock != "0x2" || query.ToBlock != "0x3" || len(query.Address) != 1 || query.Address[0] != "0x1111111111111111111111111111111111111111" {
		t.Errorf("unexpected query: %+v", query)
	}
	return []types.Log{{
		Address: common.HexToAddress("0x1111111111111111111111111111111111111111"), BlockNumber: 2,
		BlockHash: common.HexToHash("0xa1"), TxHash: common.HexToHash("0xb1"),
		Topics: []common.Hash{crypto.Keccak256Hash([]byte("RoundOpened(uint256,bytes32)")), common.BigToHash(big.NewInt(7))},
		Data:   common.HexToHash("0xc1").Bytes(),
	}, betRPCLog()}
}

func betRPCLog() types.Log {
	data := append(common.LeftPadBytes(big.NewInt(100).Bytes(), 32), common.HexToHash("0xd1").Bytes()...)
	data = append(data, common.LeftPadBytes(big.NewInt(1800000300).Bytes(), 32)...)
	data = append(data, make([]byte, 64)...)
	return types.Log{
		Address: common.HexToAddress("0x1111111111111111111111111111111111111111"), BlockNumber: 3,
		BlockHash: common.HexToHash("0xa2"), TxHash: common.HexToHash("0xb2"),
		Topics: []common.Hash{crypto.Keccak256Hash([]byte("BetPlaced(uint256,address,uint256,bytes32,uint256,uint8,uint8)")),
			common.BigToHash(big.NewInt(7)), common.HexToHash("0x5678")},
		Data: data,
	}
}

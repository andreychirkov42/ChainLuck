package main

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common/hexutil"
	"github.com/ethereum/go-ethereum/crypto"
)

func TestRunCommandWithoutArgumentsPreparesSecrets(t *testing.T) {
	path := filepath.Join(t.TempDir(), "croupier.db")
	t.Setenv("RPC_URL", testNode(t, ""))
	t.Setenv("DB_PATH", path)
	t.Setenv("CASINO_ADDRESS", "")
	if err := runCommand(nil); err != nil {
		t.Fatal(err)
	}
	assertStoredSecrets(t, path)
}

func TestRunCommandRejectsUnknownArgumentsWithoutEcho(t *testing.T) {
	for _, args := range [][]string{{"private-value"}, {"contract", "private-value"}} {
		if err := runCommand(args); err == nil || strings.Contains(err.Error(), "private-value") {
			t.Fatalf("runCommand error = %v", err)
		}
	}
}

func TestContractCommandReadsState(t *testing.T) {
	var output bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&output, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	t.Setenv("RPC_URL", contractTestNode(t))
	t.Setenv("CASINO_ADDRESS", "0x1111111111111111111111111111111111111111")
	t.Setenv("DB_PATH", ":memory:")

	if err := runCommand([]string{"contract"}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "rounds=7") || !strings.Contains(output.String(), "block=3") {
		t.Fatalf("unexpected output: %s", output.String())
	}
}

func TestContractCommandChecksAddressBeforeContactingNode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("node contacted with invalid contract address")
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	t.Setenv("RPC_URL", server.URL)
	t.Setenv("CASINO_ADDRESS", "private-value")
	if err := runCommand([]string{"contract"}); err == nil || !strings.Contains(err.Error(), "CASINO_ADDRESS") {
		t.Fatalf("runCommand error = %v", err)
	}
}

func contractTestNode(t *testing.T) string {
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
		var result string
		switch request.Method {
		case "eth_chainId":
			result = "0x7a69"
		case "eth_blockNumber":
			result = "0x3"
		case "eth_call":
			result = contractCallResult(t, request.Params)
		default:
			t.Errorf("unexpected method: %s", request.Method)
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": request.ID, "result": result}); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func contractCallResult(t *testing.T, params []json.RawMessage) string {
	t.Helper()
	if len(params) != 2 || string(params[1]) != `"0x3"` {
		t.Error("calls must use the same fixed block")
		return "0x"
	}
	var call struct {
		To   string `json:"to"`
		Data string `json:"input"`
	}
	if err := json.Unmarshal(params[0], &call); err != nil {
		t.Error(err)
	}
	if call.To != "0x1111111111111111111111111111111111111111" {
		t.Error("wrong contract address")
	}
	const selectorSize = 4
	ownerSelector := hexutil.Encode(crypto.Keccak256([]byte("croupier()"))[:selectorSize])
	countSelector := hexutil.Encode(crypto.Keccak256([]byte("roundCount()"))[:selectorSize])
	switch call.Data {
	case ownerSelector:
		return "0x" + strings.Repeat("0", 24) + strings.Repeat("2", 40)
	case countSelector:
		return "0x" + strings.Repeat("0", 63) + "7"
	default:
		t.Error("unexpected getter selector")
		return "0x"
	}
}

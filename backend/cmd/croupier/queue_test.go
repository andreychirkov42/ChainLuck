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

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

func emptyQueueRPC(t *testing.T, hasInvalidLogs bool) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			ID     json.RawMessage
			Method string
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		var result any
		switch request.Method {
		case "eth_chainId":
			result = "0x7a69"
		case "eth_blockNumber":
			result = "0x0"
		case "eth_getBlockByNumber":
			result = scanHeader(0)
		case "eth_getLogs":
			result = []types.Log{}
			if hasInvalidLogs {
				result = nil
			}
		default:
			t.Errorf("unexpected RPC %s", request.Method)
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(map[string]any{"jsonrpc": "2.0", "id": request.ID, "result": result}); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	return server
}

func TestCheckQueueCommandReadsSyncedQueueWithoutSigning(t *testing.T) {
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("RPC_URL", emptyQueueRPC(t, false).URL)
	t.Setenv("CASINO_ADDRESS", betRPCLog().Address.Hex())
	t.Setenv("DB_PATH", filepath.Join(t.TempDir(), "queue.db"))
	t.Setenv("CROUPIER_PRIVATE_KEY", common.Bytes2Hex(crypto.FromECDSA(key)))
	if err := runCommand([]string{"sync-events"}); err != nil {
		t.Fatal(err)
	}
	var output bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&output, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	for range 2 {
		if err := runCommand([]string{"check-queue"}); err != nil {
			t.Fatal(err)
		}
	}
	if strings.Count(output.String(), "count=0") != 2 || strings.Contains(output.String(), "проверена готовность раунда") ||
		strings.Contains(output.String(), common.Bytes2Hex(crypto.FromECDSA(key))) {
		t.Fatalf("output=%s", output.String())
	}
}

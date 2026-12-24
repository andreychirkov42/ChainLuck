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
	"github.com/ethereum/go-ethereum/crypto"
)

func betCommandNode(t *testing.T) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			ID     json.RawMessage
			Method string
			Params []json.RawMessage
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			return
		}
		var result string
		switch request.Method {
		case "eth_blockNumber":
			result = "0x2a"
		case "eth_call":
			if len(request.Params) != 2 || string(request.Params[1]) != "\"0x2a\"" {
				t.Error("wrong block")
			}
			var msg struct{ Input string }
			if err := json.Unmarshal(request.Params[0], &msg); err != nil {
				t.Error(err)
				return
			}
			prefix := "0x" + common.Bytes2Hex(crypto.Keccak256([]byte("commitments(uint256)"))[:4])
			if strings.HasPrefix(msg.Input, prefix) {
				result = common.HexToHash("0xc1").Hex()
			} else {
				data := append(common.LeftPadBytes(common.HexToAddress("0x1234").Bytes(), 32), common.LeftPadBytes([]byte{100}, 32)...)
				data = append(data, make([]byte, 32)...)
				data = append(data, common.LeftPadBytes(big.NewInt(1800000300).Bytes(), 32)...)
				data = append(data, common.LeftPadBytes([]byte{1}, 32)...)
				data = append(data, make([]byte, 64)...)
				result = "0x" + common.Bytes2Hex(data)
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
	return server.URL
}

func TestBetCommandReadsStateWithoutDatabaseOrKey(t *testing.T) {
	t.Setenv("RPC_URL", betCommandNode(t))
	t.Setenv("CASINO_ADDRESS", "0x1111111111111111111111111111111111111111")
	t.Setenv("DB_PATH", ":memory:")
	t.Setenv("CROUPIER_PRIVATE_KEY", "")
	var output bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&output, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	if err := runCommand([]string{"bet", "1"}); err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"round=1", "block=42", "amountWei=100", "status=1"} {
		if !strings.Contains(output.String(), value) {
			t.Errorf("missing %s in %s", value, output.String())
		}
	}
}
func TestBetCommandValidatesRoundBeforeSettings(t *testing.T) {
	t.Setenv("RPC_URL", "invalid")
	for _, value := range []string{"", "0", "-1", "+1", "01", " 1", "0x1", "private-value", new(big.Int).Lsh(big.NewInt(1), 256).String()} {
		if err := runCommand([]string{"bet", value}); err == nil || !strings.Contains(err.Error(), "ROUND_ID") || strings.Contains(err.Error(), "private-value") {
			t.Fatalf("error=%v", err)
		}
	}
}

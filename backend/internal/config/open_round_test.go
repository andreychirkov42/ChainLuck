package config

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

const testOpenRoundKey = "0000000000000000000000000000000000000000000000000000000000000001"

func openRoundEnvironment(t *testing.T) {
	t.Helper()
	t.Setenv("RPC_URL", "http://127.0.0.1:8545")
	t.Setenv("DB_PATH", filepath.Join(t.TempDir(), "secrets.db"))
	t.Setenv("CASINO_ADDRESS", "0x1111111111111111111111111111111111111111")
	t.Setenv("CROUPIER_PRIVATE_KEY", testOpenRoundKey)
}

func TestLoadOpenRoundReadsSettings(t *testing.T) {
	openRoundEnvironment(t)
	for _, value := range []string{testOpenRoundKey, "0x" + testOpenRoundKey} {
		t.Setenv("CROUPIER_PRIVATE_KEY", value)
		got, err := LoadOpenRound()
		if err != nil {
			t.Fatal(err)
		}
		if got.RPCURL != "http://127.0.0.1:8545" || got.DBPath == "" ||
			got.Address != common.HexToAddress("0x1111111111111111111111111111111111111111") {
			t.Fatal("unexpected open-round settings")
		}
		if got.Key == nil || common.Bytes2Hex(crypto.FromECDSA(got.Key)) != testOpenRoundKey {
			t.Fatal("unexpected key")
		}
	}
}

func TestLoadOpenRoundRejectsInvalidSettingsWithoutEcho(t *testing.T) {
	for _, tc := range []struct{ name, value string }{
		{"RPC_URL", "private-url-value"},
		{"DB_PATH", ":memory:"},
		{"CASINO_ADDRESS", "private-address-value"},
		{"CASINO_ADDRESS", ""},
		{"CROUPIER_PRIVATE_KEY", ""},
		{"CROUPIER_PRIVATE_KEY", "private-key-value"},
		{"CROUPIER_PRIVATE_KEY", strings.Repeat("0", 64)},
		{"CROUPIER_PRIVATE_KEY", strings.Repeat("f", 64)},
	} {
		t.Run(tc.name+tc.value, func(t *testing.T) {
			openRoundEnvironment(t)
			t.Setenv(tc.name, tc.value)
			_, err := LoadOpenRound()
			if err == nil || !strings.Contains(err.Error(), tc.name) {
				t.Fatalf("expected validation error for %s", tc.name)
			}
			if tc.value != "" && strings.Contains(err.Error(), tc.value) {
				t.Fatal("error exposed environment value")
			}
		})
	}
}

package config

import (
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/common"
)

func TestLoadContractReadsAddressWithoutDatabaseSettings(t *testing.T) {
	const address = "0x1111111111111111111111111111111111111111"
	t.Setenv("RPC_URL", "")
	t.Setenv("DB_PATH", ":memory:")
	t.Setenv("CASINO_ADDRESS", address)

	got, err := LoadContract()
	if err != nil {
		t.Fatal(err)
	}
	if got.RPCURL != "http://127.0.0.1:8545" || got.Address != common.HexToAddress(address) {
		t.Fatalf("unexpected contract settings: %+v", got)
	}
}

func TestLoadContractRejectsInvalidAddressWithoutEcho(t *testing.T) {
	t.Setenv("RPC_URL", "http://127.0.0.1:8545")
	for _, value := range []string{"", "private-value", "0x0000000000000000000000000000000000000000"} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("CASINO_ADDRESS", value)
			_, err := LoadContract()
			if err == nil || !strings.Contains(err.Error(), "CASINO_ADDRESS") {
				t.Fatalf("LoadContract error = %v", err)
			}
			if value != "" && strings.Contains(err.Error(), value) {
				t.Fatal("address value echoed in error")
			}
		})
	}
}

func TestLoadContractRejectsInvalidNodeURL(t *testing.T) {
	t.Setenv("RPC_URL", "invalid")
	t.Setenv("CASINO_ADDRESS", "0x1111111111111111111111111111111111111111")
	if _, err := LoadContract(); err == nil || !strings.Contains(err.Error(), "RPC_URL") {
		t.Fatalf("LoadContract error = %v", err)
	}
}

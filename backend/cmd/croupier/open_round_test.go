package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andreychirkov42/ChainLuck/backend/internal/secrets"
	"github.com/andreychirkov42/ChainLuck/backend/internal/storage"
	"github.com/ethereum/go-ethereum/common"
)

func TestParseCommitmentAcceptsExactBytes32(t *testing.T) {
	value := "0x" + strings.Repeat("aB", common.HashLength)
	got, err := parseCommitment(value)
	if err != nil {
		t.Fatal(err)
	}
	if got != common.HexToHash(value) {
		t.Fatal("commitment changed during parsing")
	}
}

func TestRunOpenRoundRejectsInvalidHashBeforeSettingsOrNetwork(t *testing.T) {
	t.Setenv("RPC_URL", "invalid")
	for _, value := range []string{"", "private-value", strings.Repeat("1", 64),
		"0x" + strings.Repeat("1", 63), "0x" + strings.Repeat("1", 65), "0x" + strings.Repeat("g", 64)} {
		if err := runOpenRound(value); err == nil || !strings.Contains(err.Error(), "HASH") ||
			strings.Contains(err.Error(), "private-value") {
			t.Fatal("expected safe HASH validation before settings")
		}
	}
}

func TestRunOpenRoundValidatesKeyBeforeContactingNode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("node contacted with invalid key")
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	t.Setenv("RPC_URL", server.URL)
	t.Setenv("DB_PATH", filepath.Join(t.TempDir(), "secrets.db"))
	t.Setenv("CASINO_ADDRESS", "0x1111111111111111111111111111111111111111")
	t.Setenv("CROUPIER_PRIVATE_KEY", "private-key-value")

	err := runCommand([]string{"open-round", "0x" + strings.Repeat("1", 64)})

	if err == nil || !strings.Contains(err.Error(), "CROUPIER_PRIVATE_KEY") ||
		strings.Contains(err.Error(), "private-key-value") {
		t.Fatal("expected private key validation without exposing it")
	}
}

func TestRunCommandRejectsIncorrectOpenRoundArgumentsWithoutEcho(t *testing.T) {
	for _, args := range [][]string{{"open-round"}, {"open-round", "private-value", "private-value"}} {
		if err := runCommand(args); err == nil || strings.Contains(err.Error(), "private-value") {
			t.Fatal("expected safe usage error")
		}
	}
}

func TestCheckQueueValidatesKeyBeforeNetwork(t *testing.T) {
	t.Setenv("RPC_URL", "http://127.0.0.1:1")
	t.Setenv("DB_PATH", "queue.db")
	t.Setenv("CASINO_ADDRESS", "0x1111111111111111111111111111111111111111")
	t.Setenv("CROUPIER_PRIVATE_KEY", "private-value")
	for _, command := range []string{"check-queue", "watch-queue"} {
		err := runCommand([]string{command})
		if err == nil || !strings.Contains(err.Error(), "CROUPIER_PRIVATE_KEY") || strings.Contains(err.Error(), "private-value") {
			t.Fatalf("error=%v", err)
		}
	}
}

func TestRunOpenRoundHidesRPCResponseAndURL(t *testing.T) {
	path := filepath.Join(t.TempDir(), "secrets.db")
	secret := secrets.Secret{1}
	store, err := storage.Open(context.Background(), path)
	if err != nil {
		t.Fatal(err)
	}
	saveErr := store.SaveSecret(context.Background(), secret)
	closeErr := store.Close()
	if saveErr != nil {
		t.Fatal(saveErr)
	}
	if closeErr != nil {
		t.Fatal(closeErr)
	}
	t.Setenv("RPC_URL", testNode(t, "eth_chainId")+"/private-path?key=private-query")
	t.Setenv("DB_PATH", path)
	t.Setenv("CASINO_ADDRESS", "0x1111111111111111111111111111111111111111")
	t.Setenv("CROUPIER_PRIVATE_KEY", strings.Repeat("0", 63)+"1")

	err = runCommand([]string{"open-round", secret.Hash().Hex()})

	if err == nil {
		t.Fatal("expected RPC error")
	}
	for _, value := range []string{"test failure", "private-path", "private-query"} {
		if strings.Contains(err.Error(), value) {
			t.Fatal("RPC error exposed response or URL")
		}
	}
}

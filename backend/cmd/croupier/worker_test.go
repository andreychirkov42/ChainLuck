package main

import (
	"context"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andreychirkov42/ChainLuck/backend/internal/config"
	"github.com/andreychirkov42/ChainLuck/backend/internal/storage"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
	"github.com/ethereum/go-ethereum/ethclient"
)

func TestWorkerRejectsInvalidSettingsBeforeKeyOrNetwork(t *testing.T) {
	t.Setenv("POOL_SIZE", "private-value")
	t.Setenv("RPC_URL", "http://127.0.0.1:1")
	for _, watch := range []bool{false, true} {
		err := runWorker(watch)
		if err == nil || !strings.Contains(err.Error(), "POOL_SIZE") || strings.Contains(err.Error(), "private-value") {
			t.Fatalf("error=%v", err)
		}
	}
}

func TestWorkerRejectsInvalidKeyBeforeDatabase(t *testing.T) {
	t.Setenv("POOL_SIZE", "")
	t.Setenv("REVEAL_GAS_LIMIT", "")
	t.Setenv("RPC_URL", "http://127.0.0.1:1")
	t.Setenv("CASINO_ADDRESS", "0x1111111111111111111111111111111111111111")
	t.Setenv("DB_PATH", filepath.Join(t.TempDir(), "worker.db"))
	t.Setenv("CROUPIER_PRIVATE_KEY", "private-value")
	if err := runWorker(false); err == nil || !strings.Contains(err.Error(), "CROUPIER_PRIVATE_KEY") || strings.Contains(err.Error(), "private-value") {
		t.Fatalf("error=%v", err)
	}
}

func TestProcessWorkerDoesNotRunBeforeSyncCompletes(t *testing.T) {
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	client, err := ethclient.DialContext(ctx, emptyQueueRPC(t, true).URL)
	if err != nil {
		t.Fatal(err)
	}
	defer client.Close()
	store := scanStore(t, filepath.Join(t.TempDir(), "worker.db"))
	cfg := config.OpenRound{Address: common.Address{1}, Key: key}
	err = processWorker(ctx, client, store, cfg, config.Worker{PoolSize: 1, GasLimit: 300000})
	if err == nil || !strings.Contains(err.Error(), "список событий") {
		t.Fatalf("error=%v", err)
	}
	if _, err := store.EventCursor(t.Context()); err == nil {
		t.Fatal("cursor changed on sync error")
	}
}

func TestWorkerCommandReleasesGuardOnSyncFailure(t *testing.T) {
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "worker.db")
	t.Setenv("POOL_SIZE", "")
	t.Setenv("REVEAL_GAS_LIMIT", "")
	t.Setenv("RPC_URL", emptyQueueRPC(t, true).URL)
	t.Setenv("CASINO_ADDRESS", "0x1111111111111111111111111111111111111111")
	t.Setenv("DB_PATH", path)
	t.Setenv("CROUPIER_PRIVATE_KEY", common.Bytes2Hex(crypto.FromECDSA(key)))
	if err := runWorker(false); err == nil {
		t.Fatal("expected sync error")
	}
	lock, err := storage.AcquireWorker(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	if err := lock.Close(); err != nil {
		t.Fatal(err)
	}
}

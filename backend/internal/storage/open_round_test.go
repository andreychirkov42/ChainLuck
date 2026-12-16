package storage

import (
	"bytes"
	"context"
	"database/sql"
	"errors"
	"math"
	"path/filepath"
	"slices"
	"testing"

	"github.com/andreychirkov42/ChainLuck/backend/internal/secrets"
	"github.com/ethereum/go-ethereum/common"
)

func TestOpenRoundTransactionSurvivesRestartAndRetry(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "croupier.db")
	secret := secrets.Generate()
	hash, genesis, raw := secret.Hash(), common.Hash{1}, []byte{2, 3}
	t.Run("save", func(t *testing.T) {
		store := openTestStore(t, path)
		if err := store.SaveSecret(ctx, secret); err != nil {
			t.Fatal(err)
		}
		if _, err := store.OpenRoundTransaction(ctx, hash); !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("missing transaction: %v", err)
		}
		if _, err := store.SaveOpenRoundTransaction(ctx, hash, math.MaxUint64, genesis, raw); err != nil {
			t.Fatal(err)
		}
	})
	store := openTestStore(t, path)
	got, err := store.SaveOpenRoundTransaction(ctx, hash, 0, common.Hash{9}, []byte{4})
	if err != nil || got.Nonce != math.MaxUint64 || got.Genesis != genesis || !bytes.Equal(got.Raw, raw) {
		t.Fatalf("original transaction changed after restart: %v", err)
	}
	if saved, err := store.Secret(ctx, hash); err != nil || saved != secret {
		t.Fatalf("original secret unavailable: %v", err)
	}
}

func TestHashesExcludeUsedCommitmentsAndPreserveOrder(t *testing.T) {
	ctx := t.Context()
	store := openTestStore(t, ":memory:")
	var hashes []common.Hash
	for range 3 {
		secret := secrets.Generate()
		if err := store.SaveSecret(ctx, secret); err != nil {
			t.Fatal(err)
		}
		hashes = append(hashes, secret.Hash())
	}
	if _, err := store.SaveOpenRoundTransaction(ctx, hashes[1], 0, common.Hash{1}, []byte{1}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveOpenRoundTransaction(ctx, hashes[2], 0, common.Hash{1}, []byte{2}); err == nil {
		t.Fatal("two commitments used the same nonce")
	}
	free, err := store.Hashes(ctx)
	if err != nil || !slices.Equal(free, []common.Hash{hashes[0], hashes[2]}) {
		t.Fatalf("unexpected free commitments: %v, %v", free, err)
	}
	if added, err := store.PrepareSecrets(ctx, 3); err != nil || added != 1 {
		t.Fatalf("refill added %d, want 1: %v", added, err)
	}
}

func TestSaveOpenRoundTransactionRejectsInvalidInput(t *testing.T) {
	ctx := t.Context()
	store := openTestStore(t, ":memory:")
	secret := secrets.Generate()
	if err := store.SaveSecret(ctx, secret); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		hash, genesis common.Hash
		raw           []byte
	}{
		{secret.Hash(), common.Hash{}, []byte{1}},
		{secret.Hash(), common.Hash{1}, nil},
		{common.Hash{2}, common.Hash{1}, []byte{1}},
	} {
		if _, err := store.SaveOpenRoundTransaction(ctx, tc.hash, 0, tc.genesis, tc.raw); err == nil {
			t.Fatal("invalid transaction was saved")
		}
	}
	if _, err := store.db.Exec("UPDATE secrets SET secret = zeroblob(32)"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveOpenRoundTransaction(ctx, secret.Hash(), 0, common.Hash{1}, []byte{1}); err == nil {
		t.Fatal("transaction saved for a damaged secret")
	}
}

func TestOpenRoundOperationsHonorCancellation(t *testing.T) {
	store := openTestStore(t, ":memory:")
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := store.Hashes(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Hashes: %v", err)
	}
	if _, err := store.OpenRoundTransaction(ctx, common.Hash{1}); !errors.Is(err, context.Canceled) {
		t.Fatalf("OpenRoundTransaction: %v", err)
	}
	if _, err := store.SaveOpenRoundTransaction(ctx, common.Hash{1}, 0, common.Hash{1}, []byte{1}); !errors.Is(err, context.Canceled) {
		t.Fatalf("SaveOpenRoundTransaction: %v", err)
	}
}

func TestOpenRoundTransactionRejectsMalformedNonce(t *testing.T) {
	store := openTestStore(t, ":memory:")
	secret := secrets.Generate()
	if err := store.SaveSecret(t.Context(), secret); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveOpenRoundTransaction(t.Context(), secret.Hash(), 1, common.Hash{1}, []byte{1}); err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"01", "-1", "18446744073709551616"} {
		if _, err := store.db.Exec("UPDATE open_rounds SET nonce = ?", value); err != nil {
			t.Fatal(err)
		}
		if _, err := store.OpenRoundTransaction(t.Context(), secret.Hash()); err == nil {
			t.Fatalf("accepted malformed nonce %q", value)
		}
	}
}

func TestConcurrentSavesReturnSameOpenRoundTransaction(t *testing.T) {
	ctx := t.Context()
	store := openTestStore(t, ":memory:")
	secret := secrets.Generate()
	if err := store.SaveSecret(ctx, secret); err != nil {
		t.Fatal(err)
	}
	type result struct {
		tx  RoundTransaction
		err error
	}
	results := make(chan result, 2)
	for nonce := range uint64(2) {
		go func() {
			tx, err := store.SaveOpenRoundTransaction(ctx, secret.Hash(), nonce, common.Hash{1}, []byte{byte(nonce)})
			results <- result{tx, err}
		}()
	}
	a, b := <-results, <-results
	if a.err != nil || b.err != nil {
		t.Fatalf("concurrent saves: %v, %v", a.err, b.err)
	}
	if a.tx.Nonce != b.tx.Nonce || !bytes.Equal(a.tx.Raw, b.tx.Raw) {
		t.Fatal("competing callers received different transactions")
	}
}

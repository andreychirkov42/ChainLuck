package storage

import (
	"bytes"
	"database/sql"
	"errors"
	"path/filepath"
	"testing"

	"github.com/andreychirkov42/ChainLuck/backend/internal/secrets"
	"github.com/ethereum/go-ethereum/common"
)

func TestRevealSharesNonceWithOpenAndSurvivesRestart(t *testing.T) {
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "rounds.db")
	first, second := secrets.Generate(), secrets.Generate()
	hash, genesis := first.Hash(), common.Hash{1}
	record := RoundTransaction{Nonce: 8, Genesis: genesis, Raw: []byte{2}}
	t.Run("save", func(t *testing.T) {
		store := openTestStore(t, path)
		for _, secret := range []secrets.Secret{first, second} {
			if err := store.SaveSecret(ctx, secret); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := store.SaveRevealTransaction(ctx, hash, record); err == nil {
			t.Fatal("missing opening")
		}
		if _, err := store.SaveOpenRoundTransaction(ctx, hash, 7, genesis, []byte{1}); err != nil {
			t.Fatal(err)
		}
		for _, bad := range []RoundTransaction{{7, genesis, []byte{2}}, {8, common.Hash{3}, []byte{2}}, {8, genesis, nil}} {
			if _, err := store.SaveRevealTransaction(ctx, hash, bad); err == nil {
				t.Fatal("accepted invalid reveal")
			}
		}
		if _, err := store.RevealTransaction(ctx, hash); !errors.Is(err, sql.ErrNoRows) {
			t.Fatalf("unexpected record: %v", err)
		}
		if _, err := store.SaveRevealTransaction(ctx, hash, record); err != nil {
			t.Fatal(err)
		}
	})
	store := openTestStore(t, path)
	got, err := store.SaveRevealTransaction(ctx, hash, RoundTransaction{9, genesis, []byte{3}})
	if err != nil || got.Nonce != 8 || !bytes.Equal(got.Raw, record.Raw) {
		t.Fatalf("changed reveal: %v", err)
	}
	if _, err := store.SaveOpenRoundTransaction(ctx, second.Hash(), 8, genesis, []byte{4}); err == nil {
		t.Fatal("reused reveal nonce for opening")
	}
	if _, err := store.SaveOpenRoundTransaction(ctx, second.Hash(), 9, genesis, []byte{4}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveRevealTransaction(ctx, second.Hash(), record); err == nil {
		t.Fatal("reused nonce for second reveal")
	}
}

func TestConcurrentOpeningAndRevealShareOnlyOneNonce(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rounds.db")
	a, b := openTestStore(t, path), openTestStore(t, path)
	first, second := secrets.Generate(), secrets.Generate()
	ctx := t.Context()
	genesis := common.Hash{8}
	for _, secret := range []secrets.Secret{first, second} {
		if err := a.SaveSecret(ctx, secret); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := a.SaveOpenRoundTransaction(ctx, first.Hash(), 1, genesis, []byte{1}); err != nil {
		t.Fatal(err)
	}
	results := make(chan error, 2)
	go func() {
		_, err := a.SaveOpenRoundTransaction(ctx, second.Hash(), 2, genesis, []byte{2})
		results <- err
	}()
	go func() {
		_, err := b.SaveRevealTransaction(ctx, first.Hash(), RoundTransaction{2, genesis, []byte{3}})
		results <- err
	}()
	firstErr, secondErr := <-results, <-results
	if (firstErr == nil) == (secondErr == nil) {
		t.Fatalf("expected one winner: %v %v", firstErr, secondErr)
	}
	var count int
	err := a.db.QueryRowContext(ctx, `SELECT (SELECT count(*) FROM open_rounds WHERE nonce='2')+
 (SELECT count(*) FROM reveals WHERE nonce='2')`).Scan(&count)
	if err != nil || count != 1 {
		t.Fatalf("count=%d error=%v", count, err)
	}
}

func TestRevealArchiveOnlyMovesTheExpectedTransaction(t *testing.T) {
	ctx := t.Context()
	store := openTestStore(t, filepath.Join(t.TempDir(), "recovery.db"))
	secret := secrets.Generate()
	hash, genesis, txHash := secret.Hash(), common.Hash{1}, common.Hash{2}
	if err := store.SaveSecret(ctx, secret); err != nil {
		t.Fatal(err)
	}
	if _, err := store.SaveOpenRoundTransaction(ctx, hash, 7, genesis, []byte{1}); err != nil {
		t.Fatal(err)
	}
	original := RoundTransaction{Nonce: 8, Genesis: genesis, Raw: []byte{2}}
	if _, err := store.SaveRevealTransaction(ctx, hash, original); err != nil {
		t.Fatal(err)
	}
	if err := store.MarkRevealChecked(ctx, hash, txHash, genesis, []byte{3}); err == nil {
		t.Fatal("confirmed wrong bytes")
	}
	if err := store.RetireReveal(ctx, hash, txHash, []byte{3}); err == nil {
		t.Fatal("archived wrong bytes")
	}
	if err := store.RetireReveal(ctx, hash, txHash, original.Raw); err != nil {
		t.Fatal(err)
	}
	var raw []byte
	err := store.db.QueryRowContext(ctx, "SELECT raw_tx FROM retired_reveals WHERE tx_hash=?", txHash[:]).Scan(&raw)
	if err != nil || !bytes.Equal(raw, original.Raw) {
		t.Fatalf("archive=%x err=%v", raw, err)
	}
	next := RoundTransaction{Nonce: 8, Genesis: genesis, Raw: []byte{4}}
	saved, err := store.SaveRevealTransaction(ctx, hash, next)
	if err != nil || !bytes.Equal(saved.Raw, next.Raw) {
		t.Fatalf("replacement=%x err=%v", saved.Raw, err)
	}
	if err := store.MarkRevealChecked(ctx, hash, common.Hash{4}, genesis, next.Raw); err != nil {
		t.Fatal(err)
	}
	if err := store.RetireReveal(ctx, hash, common.Hash{4}, next.Raw); err == nil {
		t.Fatal("archived confirmed transaction")
	}
}

package storage

import (
	"context"
	"errors"
	"path/filepath"
	"testing"

	"github.com/andreychirkov42/ChainLuck/backend/internal/secrets"
)

func secretCount(t *testing.T, store *Store) int {
	t.Helper()
	var count int
	if err := store.db.QueryRow("SELECT count(*) FROM secrets").Scan(&count); err != nil {
		t.Fatal(err)
	}
	return count
}

func TestPrepareSecretsAddsOnlyMissingRecords(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		initial, added, total int
	}{
		{"empty", 0, 10, 10},
		{"partial", 7, 3, 10},
		{"full", 10, 0, 10},
		{"above_target", 12, 0, 12},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			store := openTestStore(t, ":memory:")
			for range tc.initial {
				if err := store.SaveSecret(ctx, secrets.Generate()); err != nil {
					t.Fatal(err)
				}
			}

			added, err := store.PrepareSecrets(ctx, 10)

			if err != nil {
				t.Fatal(err)
			}
			if total := secretCount(t, store); added != tc.added || total != tc.total {
				t.Fatalf("added %d, total %d; want %d, %d", added, total, tc.added, tc.total)
			}
		})
	}
}

func TestPrepareSecretsPreservesExistingSecretAfterReopening(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "secrets.db")
	original := secrets.Secret{1, 2, 3}
	t.Run("first_start", func(t *testing.T) {
		store := openTestStore(t, path)
		if err := store.SaveSecret(ctx, original); err != nil {
			t.Fatal(err)
		}
		if added, err := store.PrepareSecrets(ctx, 3); err != nil || added != 2 {
			t.Fatalf("PrepareSecrets() = %d, %v; want 2, nil", added, err)
		}
	})
	reopened := openTestStore(t, path)
	added, err := reopened.PrepareSecrets(ctx, 3)
	if err != nil {
		t.Fatal(err)
	}
	if total := secretCount(t, reopened); added != 0 || total != 3 {
		t.Fatalf("added %d, total %d after restart; want 0, 3", added, total)
	}
	got, err := reopened.Secret(ctx, original.Hash())
	if err != nil || got != original {
		t.Fatalf("existing secret was lost: %v", err)
	}
}

func TestPrepareSecretsRollsBackWholeBatchOnInsertError(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t, ":memory:")
	original := secrets.Secret{1}
	if err := store.SaveSecret(ctx, original); err != nil {
		t.Fatal(err)
	}
	_, err := store.db.Exec(`CREATE TRIGGER reject_secret BEFORE INSERT ON secrets
		WHEN (SELECT count(*) FROM secrets) >= 2
		BEGIN SELECT RAISE(ABORT, 'test failure'); END`)
	if err != nil {
		t.Fatal(err)
	}

	added, err := store.PrepareSecrets(ctx, 4)

	if err == nil || added != 0 {
		t.Fatalf("PrepareSecrets() = %d, %v; want 0 and insert error", added, err)
	}
	if count := secretCount(t, store); count != 1 {
		t.Fatalf("partial batch survived rollback: %d records", count)
	}
	if got, err := store.Secret(ctx, original.Hash()); err != nil || got != original {
		t.Fatalf("original secret was lost: %v", err)
	}
}

func TestPrepareSecretsRejectsInvalidTarget(t *testing.T) {
	store := openTestStore(t, ":memory:")
	for _, target := range []int{-1, 0} {
		if _, err := store.PrepareSecrets(context.Background(), target); err == nil {
			t.Errorf("PrepareSecrets() accepted target %d", target)
		}
	}
	if secretCount(t, store) != 0 {
		t.Fatal("invalid target changed database")
	}
}

func TestPrepareSecretsHonorsCancelledContext(t *testing.T) {
	store := openTestStore(t, ":memory:")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	_, err := store.PrepareSecrets(ctx, 3)

	if !errors.Is(err, context.Canceled) {
		t.Fatalf("PrepareSecrets() error = %v, want context.Canceled", err)
	}
	if secretCount(t, store) != 0 {
		t.Fatal("cancelled operation changed database")
	}
}

func TestPrepareSecretsReturnsErrorForMissingTable(t *testing.T) {
	store := openTestStore(t, ":memory:")
	if _, err := store.db.Exec("DROP TABLE secrets"); err != nil {
		t.Fatal(err)
	}

	if _, err := store.PrepareSecrets(context.Background(), 3); err == nil {
		t.Fatal("PrepareSecrets() ignored missing table")
	}
}

func TestPrepareSecretsReturnsErrorAfterClose(t *testing.T) {
	store := openTestStore(t, ":memory:")
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	if added, err := store.PrepareSecrets(context.Background(), 3); err == nil || added != 0 {
		t.Fatalf("PrepareSecrets() = %d, %v; want 0 and database error", added, err)
	}
}

package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"testing"

	"github.com/andreychirkov42/ChainLuck/backend/internal/secrets"
)

func openTestStore(t *testing.T, path string) *Store {
	t.Helper()
	store, err := Open(context.Background(), path)
	if err != nil {
		t.Fatalf("Open(): %v", err)
	}
	t.Cleanup(func() {
		if err := store.Close(); err != nil {
			t.Errorf("Close(): %v", err)
		}
	})
	return store
}

func TestSecretSurvivesReopeningDatabase(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "secrets.db")
	secret := secrets.Secret{1, 2, 3}
	store, err := Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	saveErr := store.SaveSecret(ctx, secret)
	closeErr := store.Close()
	if err := errors.Join(saveErr, closeErr); err != nil {
		t.Fatal(err)
	}

	reopened := openTestStore(t, path)
	got, err := reopened.Secret(ctx, secret.Hash())
	if err != nil {
		t.Fatal(err)
	}
	if got != secret {
		t.Fatal("saved secret changed after reopening")
	}
}

func TestSaveSecretRejectsDuplicateWithoutLosingOriginal(t *testing.T) {
	ctx := context.Background()
	store := openTestStore(t, ":memory:")
	secret := secrets.Secret{1}
	if err := store.SaveSecret(ctx, secret); err != nil {
		t.Fatal(err)
	}

	if err := store.SaveSecret(ctx, secret); err == nil {
		t.Fatal("duplicate SaveSecret() succeeded")
	}
	got, err := store.Secret(ctx, secret.Hash())
	if err != nil || got != secret {
		t.Fatalf("original secret unavailable: %v", err)
	}
}

func TestSecretReturnsNotFoundForUnknownHash(t *testing.T) {
	store := openTestStore(t, ":memory:")

	_, err := store.Secret(context.Background(), (secrets.Secret{1}).Hash())

	if !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("Secret() error = %v, want sql.ErrNoRows", err)
	}
}

func TestOpenRejectsInvalidPath(t *testing.T) {
	for _, path := range []string{"", filepath.Join(t.TempDir(), "missing", "secrets.db")} {
		t.Run(path, func(t *testing.T) {
			store, err := Open(context.Background(), path)
			if err == nil {
				if closeErr := store.Close(); closeErr != nil {
					t.Error(closeErr)
				}
				t.Fatal("Open() accepted invalid path")
			}
		})
	}
}

func TestStoreReturnsErrorsAfterClose(t *testing.T) {
	ctx := context.Background()
	store, err := Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	if err := store.Close(); err != nil {
		t.Fatal(err)
	}
	secret := secrets.Secret{1}

	if err := store.SaveSecret(ctx, secret); err == nil {
		t.Fatal("SaveSecret() on closed database succeeded")
	}
	if _, err := store.Secret(ctx, secret.Hash()); err == nil {
		t.Fatal("Secret() on closed database succeeded")
	}
}

func TestSecretRejectsCorruptedData(t *testing.T) {
	for _, size := range []int{1, secrets.Size} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			ctx := context.Background()
			store := openTestStore(t, ":memory:")
			secret := secrets.Secret{1}
			if err := store.SaveSecret(ctx, secret); err != nil {
				t.Fatal(err)
			}
			if _, err := store.db.ExecContext(ctx, "PRAGMA ignore_check_constraints = ON"); err != nil {
				t.Fatal(err)
			}
			if _, err := store.db.ExecContext(ctx, "UPDATE secrets SET secret = zeroblob(?)", size); err != nil {
				t.Fatal(err)
			}

			if _, err := store.Secret(ctx, secret.Hash()); err == nil {
				t.Fatal("Secret() accepted corrupted data")
			}
		})
	}
}

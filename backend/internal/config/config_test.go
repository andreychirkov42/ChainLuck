package config

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadUsesDefaultsWhenVariablesAreUnset(t *testing.T) {
	t.Setenv("RPC_URL", "")
	t.Setenv("DB_PATH", "")

	got, err := Load()

	if err != nil {
		t.Fatal(err)
	}
	if got.RPCURL != "http://127.0.0.1:8545" || got.DBPath != "croupier.db" {
		t.Fatalf("unexpected defaults: %+v", got)
	}
}

func TestLoadUsesEnvironmentSettings(t *testing.T) {
	path := filepath.Join(t.TempDir(), "secrets.sqlite")
	t.Setenv("DB_PATH", path)
	t.Setenv("RPC_URL", "https://example.com/rpc")
	got, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.RPCURL != "https://example.com/rpc" || got.DBPath != path {
		t.Fatalf("unexpected settings: %+v", got)
	}
}

func TestLoadRejectsInvalidRPCURL(t *testing.T) {
	for _, value := range []string{
		"://invalid", "localhost:8545", "ftp://example.com", "http://",
		"http://user:password@example.com", "http://example.com/#fragment",
		"http://example.com:bad", "http://example.com:65536", "http://example.com:0",
		"http://[::1", "http://:8545",
		"https://example.com/private-token?key=query-token#fragment",
	} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("RPC_URL", value)
			t.Setenv("DB_PATH", "secrets.db")

			_, err := Load()

			if err == nil || !strings.Contains(err.Error(), "RPC_URL") {
				t.Fatalf("Load() error = %v, want RPC_URL validation error", err)
			}
			for _, credential := range []string{"password", "private-token", "query-token"} {
				if strings.Contains(err.Error(), credential) {
					t.Fatal("validation error exposed credentials")
				}
			}
		})
	}
}

func TestLoadRejectsInvalidDatabasePath(t *testing.T) {
	for _, value := range []string{
		"secrets.txt", "secrets.data", "secrets",
		":memory:", "file:secrets.db", "file:///data/secrets.db",
		" secrets.db", "secrets.db ", "data?.db", "data*.db", "line\nbreak.db", "line\rbreak.db",
	} {
		t.Run(value, func(t *testing.T) {
			t.Setenv("RPC_URL", "http://127.0.0.1:8545")
			t.Setenv("DB_PATH", value)

			_, err := Load()

			if err == nil || !strings.Contains(err.Error(), "DB_PATH") {
				t.Fatalf("Load() error = %v, want DB_PATH validation error", err)
			}
		})
	}
}

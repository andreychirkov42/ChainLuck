package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/andreychirkov42/ChainLuck/backend/internal/secrets"
)

func testNode(t *testing.T, failedMethod string) string {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var request struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		response := map[string]any{"jsonrpc": "2.0", "id": request.ID}
		if request.Method == failedMethod {
			response["error"] = map[string]any{"code": -32000, "message": "test failure"}
		} else {
			switch request.Method {
			case "eth_chainId":
				response["result"] = "0x7a69"
			case "eth_blockNumber":
				response["result"] = "0x0"
			default:
				t.Errorf("unexpected method: %s", request.Method)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		if err := json.NewEncoder(w).Encode(response); err != nil {
			t.Error(err)
		}
	}))
	t.Cleanup(server.Close)
	return server.URL
}

func TestRunPersistsNewSecretOnEveryStart(t *testing.T) {
	path := filepath.Join(t.TempDir(), "croupier.db")
	t.Setenv("RPC_URL", testNode(t, ""))
	t.Setenv("DB_PATH", path)

	if err := run(); err != nil {
		t.Fatal(err)
	}
	if err := run(); err != nil {
		t.Fatal(err)
	}
	assertStoredSecrets(t, path)
}

func assertStoredSecrets(t *testing.T, path string) {
	t.Helper()
	db, err := sql.Open("sqlite", path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := db.Close(); err != nil {
			t.Error(err)
		}
	})
	rows, err := db.Query("SELECT hash, secret FROM secrets")
	if err != nil {
		t.Fatal(err)
	}
	assertSecretRows(t, rows)
}

func assertSecretRows(t *testing.T, rows *sql.Rows) {
	t.Helper()
	var count int
	for rows.Next() {
		var hash, data []byte
		if err := rows.Scan(&hash, &data); err != nil {
			t.Error(err)
			break
		}
		if len(data) != secrets.Size {
			t.Error("invalid secret length")
			break
		}
		want := secrets.Secret(data).Hash()
		if !bytes.Equal(hash, want[:]) {
			t.Error("saved hash does not match secret")
		}
		count++
	}
	if err := rows.Err(); err != nil {
		t.Error(err)
	}
	if err := rows.Close(); err != nil {
		t.Error(err)
	}
	const wantCount = 2
	if count != wantCount {
		t.Errorf("saved %d secrets, want %d", count, wantCount)
	}
}

func TestRunReturnsNodeErrors(t *testing.T) {
	for _, tc := range []struct{ method, want string }{
		{"eth_chainId", "получение chain id"},
		{"eth_blockNumber", "получение номера блока"},
	} {
		t.Run(tc.method, func(t *testing.T) {
			t.Setenv("RPC_URL", testNode(t, tc.method))
			t.Setenv("DB_PATH", filepath.Join(t.TempDir(), "croupier.db"))
			if err := run(); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("run() error = %v, want %s", err, tc.want)
			} else if strings.Contains(err.Error(), "test failure") {
				t.Fatal("node response exposed in error")
			}
		})
	}
}

func TestRunRejectsInvalidNodeURL(t *testing.T) {
	t.Setenv("RPC_URL", "://invalid")
	if err := run(); err == nil || !strings.Contains(err.Error(), "RPC_URL") {
		t.Fatalf("run() error = %v, want RPC_URL validation error", err)
	}
}

func TestRunRejectsInvalidDatabasePathBeforeContactingNode(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("node contacted with invalid settings")
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()
	t.Setenv("RPC_URL", server.URL)
	t.Setenv("DB_PATH", ":memory:")

	if err := run(); err == nil || !strings.Contains(err.Error(), "DB_PATH") {
		t.Fatalf("run() error = %v, want DB_PATH validation error", err)
	}
}

func TestRunReturnsDatabaseError(t *testing.T) {
	t.Setenv("RPC_URL", testNode(t, ""))
	t.Setenv("DB_PATH", filepath.Join(t.TempDir(), "missing", "croupier.db"))
	if err := run(); err == nil || !strings.Contains(err.Error(), "создание таблицы секретов") {
		t.Fatalf("run() error = %v, want database initialization error", err)
	}
}

func TestCreateAndSaveSecretHonorsCancelledContext(t *testing.T) {
	path := filepath.Join(t.TempDir(), "croupier.db")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := createAndSaveSecret(ctx, path); !errors.Is(err, context.Canceled) {
		t.Fatalf("createAndSaveSecret() error = %v, want context.Canceled", err)
	}
}

func TestRunHidesNodeAddressInLogsAndErrors(t *testing.T) {
	var output bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&output, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	t.Setenv("RPC_URL", testNode(t, "")+"/private-path?key=private-query")
	t.Setenv("DB_PATH", filepath.Join(t.TempDir(), "secrets.db"))
	if err := run(); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(output.String(), "private-path") || strings.Contains(output.String(), "private-query") {
		t.Fatal("node address exposed in logs")
	}
	server := httptest.NewServer(http.NotFoundHandler())
	server.Close()
	t.Setenv("RPC_URL", server.URL+"/private-path?key=private-query")
	err := run()
	if err == nil || strings.Contains(err.Error(), "private-path") || strings.Contains(err.Error(), "private-query") {
		t.Fatalf("unsafe connection error: %v", err)
	}
}

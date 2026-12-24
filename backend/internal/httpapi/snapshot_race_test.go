package httpapi

import (
	"context"
	"net/http/httptest"
	"testing"

	"github.com/andreychirkov42/ChainLuck/backend/internal/storage"
)

type advancingPoolStore struct{ *statsTestStore }

func (s *advancingPoolStore) RoundPool(context.Context) (storage.RoundPool, error) {
	s.cursor.BlockNumber++
	return storage.RoundPool{}, nil
}

func TestRoundsRejectsPoolFromNewerSnapshot(t *testing.T) {
	n, s, address := statsFixture()
	out := httptest.NewRecorder()
	NewHandler(n, &advancingPoolStore{s}, address).ServeHTTP(out, httptest.NewRequest("GET", "/api/rounds", nil))
	if out.Code != 503 {
		t.Fatalf("code=%d body=%s", out.Code, out.Body.String())
	}
}

package rounds

import (
	"math/big"
	"testing"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
)

func TestCheckActiveAllowsDeadlineEquality(t *testing.T) {
	_, n, o := setupReveal(t)
	header, err := n.HeaderByNumber(t.Context(), nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, timestamp := range []uint64{300, 301, 302} {
		state := revealState{network: networkState{block: header.Number, blockHash: header.Hash(), timestamp: timestamp},
			bet: casino.BetState{Status: casino.BetActive, Deadline: big.NewInt(301)}}
		if err := o.checkActive(t.Context(), state); (err == nil) != (timestamp <= 301) {
			t.Fatalf("timestamp=%d err=%v", timestamp, err)
		}
	}
}

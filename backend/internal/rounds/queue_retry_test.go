package rounds

import (
	"context"
	"errors"
	"math/big"
	"net"
	"strings"
	"testing"

	"github.com/andreychirkov42/ChainLuck/backend/internal/casino"
	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/core/types"
)

type queueConnectionFailure struct {
	*queueNode
	shouldFail bool
}

func (n *queueConnectionFailure) CallContract(ctx context.Context, msg ethereum.CallMsg, block *big.Int) ([]byte, error) {
	if n.shouldFail {
		n.shouldFail = false
		return nil, &net.OpError{Op: "read", Net: "tcp", Err: errors.New("private-token")}
	}
	return n.queueNode.CallContract(ctx, msg, block)
}

func TestCheckQueueCanRecoverAfterReadConnectionFailure(t *testing.T) {
	f, node, _ := setupQueue(t)
	n := &queueConnectionFailure{queueNode: node, shouldFail: true}
	opener, err := New(n, f.store, f.address, f.key)
	if err != nil {
		t.Fatal(err)
	}
	got, err := opener.CheckQueue(t.Context())
	if got != nil || !errors.Is(err, casino.ErrReadRequest) || strings.Contains(err.Error(), "private-token") {
		t.Fatalf("queue=%v err=%v", got, err)
	}
	if got, err := opener.CheckQueue(t.Context()); err != nil || len(got) != 2 || len(n.sends) != 0 {
		t.Fatalf("queue=%v err=%v", got, err)
	}
}

func TestCheckQueueRetriesNewBlockButStopsOnReplacedBlock(t *testing.T) {
	for _, name := range []string{"advance", "replaced", "genesis"} {
		t.Run(name, func(t *testing.T) {
			_, n, o := setupQueue(t)
			switch name {
			case "advance":
				n.shouldAdvance = true
			case "replaced":
				n.head = &types.Header{Number: big.NewInt(1), Time: 2}
			case "genesis":
				n.genesisTime++
			}
			got, err := o.CheckQueue(t.Context())
			if err == nil || got != nil || errors.Is(err, ErrQueueChanged) != (name == "advance") {
				t.Fatalf("queue=%v err=%v", got, err)
			}
		})
	}
}

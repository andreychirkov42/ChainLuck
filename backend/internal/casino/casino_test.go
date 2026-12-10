package casino

import (
	"bytes"
	"context"
	"errors"
	"math/big"
	"net/url"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

type callerFunc func(context.Context, ethereum.CallMsg, *big.Int) ([]byte, error)

func (call callerFunc) CallContract(ctx context.Context, msg ethereum.CallMsg, block *big.Int) ([]byte, error) {
	return call(ctx, msg, block)
}

func selector(signature string) []byte {
	return crypto.Keccak256([]byte(signature))[:4]
}

func TestStateReadsBothGettersAtRequestedBlock(t *testing.T) {
	address := common.HexToAddress("0x9876")
	owner := common.HexToAddress("0x1234")
	block := big.NewInt(42)
	count := new(big.Int).Lsh(big.NewInt(1), 200)
	calls := make(map[string]int)
	client := callerFunc(func(_ context.Context, msg ethereum.CallMsg, at *big.Int) ([]byte, error) {
		if msg.To == nil || *msg.To != address || at == nil || at.Cmp(block) != 0 {
			t.Fatalf("unexpected call destination or block: %v, %v", msg.To, at)
		}
		calls[string(msg.Data)]++
		switch {
		case bytes.Equal(msg.Data, selector("croupier()")):
			return common.LeftPadBytes(owner.Bytes(), 32), nil
		case bytes.Equal(msg.Data, selector("roundCount()")):
			return count.FillBytes(make([]byte, 32)), nil
		default:
			t.Fatalf("unexpected call data %x", msg.Data)
			return nil, nil
		}
	})
	contract, err := New(client, address)
	if err != nil {
		t.Fatal(err)
	}
	state, err := contract.State(t.Context(), block)
	if err != nil {
		t.Fatal(err)
	}
	if state.Croupier != owner || state.RoundCount == nil || state.RoundCount.Cmp(count) != 0 {
		t.Fatalf("unexpected state: %+v", state)
	}
	if calls[string(selector("croupier()"))] != 1 || calls[string(selector("roundCount()"))] != 1 {
		t.Fatal("expected one call to each getter")
	}
}

func TestStateRejectsIncompleteGetterResult(t *testing.T) {
	for _, getter := range []string{"croupier()", "roundCount()"} {
		for _, tc := range []struct {
			name string
			size int
		}{{"empty", 0}, {"short", 31}} {
			t.Run(getter+"/"+tc.name, func(t *testing.T) {
				client := callerFunc(func(_ context.Context, msg ethereum.CallMsg, _ *big.Int) ([]byte, error) {
					if bytes.Equal(msg.Data, selector(getter)) {
						return make([]byte, tc.size), nil
					}
					return common.LeftPadBytes([]byte{1}, 32), nil
				})
				contract, err := New(client, common.HexToAddress("0x9876"))
				if err != nil {
					t.Fatal(err)
				}
				state, err := contract.State(t.Context(), big.NewInt(42))
				if err == nil {
					t.Fatal("accepted incomplete response")
				}
				if state != (State{}) {
					t.Fatal("returned partial state on error")
				}
			})
		}
	}
}

func TestStateHidesRPCURLOnFailure(t *testing.T) {
	client := callerFunc(func(context.Context, ethereum.CallMsg, *big.Int) ([]byte, error) {
		return nil, &url.Error{Op: "Post", URL: "https://node.example/private-token", Err: errors.New("connection closed")}
	})
	contract, err := New(client, common.HexToAddress("0x9876"))
	if err != nil {
		t.Fatal(err)
	}
	_, err = contract.State(t.Context(), big.NewInt(42))
	if err == nil || strings.Contains(err.Error(), "private-token") {
		t.Fatal("expected an RPC error without the token")
	}
}

func TestStateHonorsCancelledContext(t *testing.T) {
	client := callerFunc(func(ctx context.Context, _ ethereum.CallMsg, _ *big.Int) ([]byte, error) {
		return nil, ctx.Err()
	})
	contract, err := New(client, common.HexToAddress("0x9876"))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := contract.State(ctx, big.NewInt(42)); !errors.Is(err, context.Canceled) {
		t.Fatalf("State() error = %v, want context.Canceled", err)
	}
}

func TestNewRejectsZeroContractAddress(t *testing.T) {
	client := callerFunc(func(context.Context, ethereum.CallMsg, *big.Int) ([]byte, error) {
		t.Fatal("called node with zero contract address")
		return nil, nil
	})
	if _, err := New(client, common.Address{}); err == nil {
		t.Fatal("accepted zero contract address")
	}
}

func TestStateRequiresExplicitNonnegativeBlock(t *testing.T) {
	client := callerFunc(func(context.Context, ethereum.CallMsg, *big.Int) ([]byte, error) {
		t.Fatal("node called for invalid block")
		return nil, nil
	})
	contract, err := New(client, common.HexToAddress("0x9876"))
	if err != nil {
		t.Fatal(err)
	}
	for _, block := range []*big.Int{nil, big.NewInt(-1)} {
		if _, err := contract.State(t.Context(), block); err == nil {
			t.Errorf("accepted block %v", block)
		}
	}
}

func TestNewRejectsMissingClient(t *testing.T) {
	if _, err := New(nil, common.HexToAddress("0x9876")); err == nil {
		t.Fatal("accepted missing RPC client")
	}
}

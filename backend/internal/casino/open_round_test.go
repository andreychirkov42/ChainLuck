package casino

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"errors"
	"math/big"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

type roundBackend struct {
	baseFee *big.Int
	failure string
	cancel  context.CancelFunc
	call    ethereum.CallMsg
	sent    int
	calls   int
}

func (backend *roundBackend) failureAt(ctx context.Context, method string) error {
	backend.calls++
	if err := ctx.Err(); err != nil {
		return err
	}
	if backend.failure == method {
		return errors.New("https://node.example/private-key-token: private RPC response")
	}
	return nil
}

func (backend *roundBackend) HeaderByNumber(ctx context.Context, _ *big.Int) (*types.Header, error) {
	if backend.cancel != nil {
		backend.cancel()
	}
	return &types.Header{BaseFee: backend.baseFee}, backend.failureAt(ctx, "header")
}

func (backend *roundBackend) SuggestGasTipCap(ctx context.Context) (*big.Int, error) {
	return big.NewInt(2), backend.failureAt(ctx, "tip")
}

func (backend *roundBackend) SuggestGasPrice(ctx context.Context) (*big.Int, error) {
	return big.NewInt(10), backend.failureAt(ctx, "price")
}

func (backend *roundBackend) PendingCodeAt(ctx context.Context, _ common.Address) ([]byte, error) {
	return []byte{0x60, 0x00}, backend.failureAt(ctx, "code")
}

func (backend *roundBackend) EstimateGas(ctx context.Context, call ethereum.CallMsg) (uint64, error) {
	backend.call = call
	return 100000, backend.failureAt(ctx, "gas")
}

func (backend *roundBackend) PendingNonceAt(ctx context.Context, _ common.Address) (uint64, error) {
	return 7, backend.failureAt(ctx, "nonce")
}

func (backend *roundBackend) SendTransaction(context.Context, *types.Transaction) error {
	backend.sent++
	return errors.New("transaction must not be sent while preparing")
}

func (backend *roundBackend) TransactionByHash(context.Context, common.Hash) (*types.Transaction, bool, error) {
	return nil, false, ethereum.NotFound
}

func roundFixture(t *testing.T) (Casino, *roundBackend, *ecdsa.PrivateKey) {
	t.Helper()
	client := callerFunc(func(context.Context, ethereum.CallMsg, *big.Int) ([]byte, error) {
		t.Fatal("preparation must not read contract state")
		return nil, nil
	})
	contract, err := New(client, common.HexToAddress("0x1234"))
	if err != nil {
		t.Fatal(err)
	}
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	return contract, &roundBackend{baseFee: big.NewInt(10)}, key
}

func TestOpenRoundDataEncodesOneCommitment(t *testing.T) {
	contract, _, _ := roundFixture(t)
	hash := common.HexToHash("0x123456")
	want := append(selector("openRound(bytes32)"), hash.Bytes()...)

	got, err := contract.OpenRoundData(hash)

	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("OpenRoundData() = %x, %v; want %x", got, err, want)
	}
}

func TestPrepareOpenRoundSignsWithoutSending(t *testing.T) {
	for _, tc := range []struct {
		name    string
		baseFee *big.Int
		txType  uint8
	}{
		{"legacy", nil, types.LegacyTxType},
		{"dynamic", big.NewInt(10), types.DynamicFeeTxType},
	} {
		t.Run(tc.name, func(t *testing.T) {
			contract, backend, key := roundFixture(t)
			backend.baseFee = tc.baseFee
			chainID := big.NewInt(31337)
			hash := common.HexToHash("0xabcdef")

			tx, err := contract.PrepareOpenRound(t.Context(), backend, key, chainID, hash)

			if err != nil {
				t.Fatal(err)
			}
			assertPreparedRound(t, contract, backend, tx, key, chainID, hash)
			if tx.Type() != tc.txType {
				t.Fatalf("transaction type = %d, want %d", tx.Type(), tc.txType)
			}
		})
	}
}

func assertPreparedRound(t *testing.T, contract Casino, backend *roundBackend, tx *types.Transaction,
	key *ecdsa.PrivateKey, chainID *big.Int, hash common.Hash) {
	t.Helper()
	wantData := append(selector("openRound(bytes32)"), hash.Bytes()...)
	if backend.sent != 0 {
		t.Fatal("preparation sent a transaction")
	}
	if tx == nil || tx.To() == nil || *tx.To() != contract.address || tx.Value().Sign() != 0 || tx.Nonce() != 7 {
		t.Fatal("unexpected recipient, value or nonce")
	}
	if !tx.Protected() || tx.ChainId().Cmp(chainID) != 0 || !bytes.Equal(tx.Data(), wantData) {
		t.Fatal("unexpected chain ID or calldata")
	}
	sender, err := types.Sender(types.LatestSignerForChainID(chainID), tx)
	if err != nil || sender != crypto.PubkeyToAddress(key.PublicKey) {
		t.Fatalf("unexpected sender %s: %v", sender, err)
	}
	if backend.call.From != sender || backend.call.To == nil || *backend.call.To != contract.address ||
		backend.call.Value == nil || backend.call.Value.Sign() != 0 || !bytes.Equal(backend.call.Data, wantData) {
		t.Fatal("gas estimation used different transaction parameters")
	}
}

func TestPrepareOpenRoundHidesBackendErrors(t *testing.T) {
	for _, failure := range []string{"header", "tip", "price", "code", "gas", "nonce"} {
		t.Run(failure, func(t *testing.T) {
			contract, backend, key := roundFixture(t)
			backend.failure = failure
			if failure == "price" {
				backend.baseFee = nil
			}

			tx, err := contract.PrepareOpenRound(t.Context(), backend, key, big.NewInt(31337), common.Hash{})

			if err == nil || tx != nil || backend.sent != 0 {
				t.Fatalf("PrepareOpenRound() = %v, %v; sent %d", tx, err, backend.sent)
			}
			if strings.Contains(err.Error(), "private-key-token") || strings.Contains(err.Error(), "private RPC response") {
				t.Fatal("preparation exposed backend error")
			}
		})
	}
}

func TestPrepareOpenRoundValidatesSigningSettingsBeforeRPC(t *testing.T) {
	contract, backend, key := roundFixture(t)
	for _, chainID := range []*big.Int{nil, big.NewInt(0), big.NewInt(-1)} {
		if tx, err := contract.PrepareOpenRound(t.Context(), backend, key, chainID, common.Hash{}); err == nil || tx != nil {
			t.Fatalf("accepted chain ID %v", chainID)
		}
	}
	if tx, err := contract.PrepareOpenRound(t.Context(), backend, nil, big.NewInt(31337), common.Hash{}); err == nil || tx != nil {
		t.Fatal("accepted missing private key")
	}
	if tx, err := contract.PrepareOpenRound(t.Context(), nil, key, big.NewInt(31337), common.Hash{}); err == nil || tx != nil {
		t.Fatal("accepted missing backend")
	}
	if backend.calls != 0 || backend.sent != 0 {
		t.Fatal("backend called before validating signing settings")
	}
}

func TestPrepareOpenRoundHonorsCancelledContext(t *testing.T) {
	contract, backend, key := roundFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	tx, err := contract.PrepareOpenRound(ctx, backend, key, big.NewInt(31337), common.Hash{})

	if tx != nil || !errors.Is(err, context.Canceled) || backend.sent != 0 {
		t.Fatalf("PrepareOpenRound() = %v, %v; sent %d", tx, err, backend.sent)
	}
}

func TestPrepareOpenRoundPropagatesContextToBackend(t *testing.T) {
	contract, backend, key := roundFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	backend.cancel = cancel

	tx, err := contract.PrepareOpenRound(ctx, backend, key, big.NewInt(31337), common.Hash{})

	if tx != nil || !errors.Is(err, context.Canceled) || backend.sent != 0 {
		t.Fatalf("PrepareOpenRound() = %v, %v; sent %d", tx, err, backend.sent)
	}
}

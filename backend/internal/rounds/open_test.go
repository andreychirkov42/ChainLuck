package rounds

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"database/sql"
	"errors"
	"math/big"
	"path/filepath"
	"testing"

	"github.com/andreychirkov42/ChainLuck/backend/internal/secrets"
	"github.com/andreychirkov42/ChainLuck/backend/internal/storage"
	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

type testNode struct {
	chain          int64
	genesisTime    uint64
	nonce          uint64
	confirmedNonce uint64
	owner          common.Address
	sends          []*types.Transaction
	beforeSend     func(*types.Transaction)
	sendErr        error
	known          bool
	receipt        *types.Receipt
}

func (n *testNode) ChainID(context.Context) (*big.Int, error) {
	return big.NewInt(n.chain), nil
}
func (n *testNode) HeaderByNumber(_ context.Context, number *big.Int) (*types.Header, error) {
	if number == nil {
		number = big.NewInt(1)
	}
	return &types.Header{Number: number, Time: n.genesisTime, GasLimit: 30000000}, nil
}
func (n *testNode) CallContract(_ context.Context, msg ethereum.CallMsg, _ *big.Int) ([]byte, error) {
	switch {
	case bytes.Equal(msg.Data, crypto.Keccak256([]byte("croupier()"))[:4]):
		return common.LeftPadBytes(n.owner.Bytes(), 32), nil
	case bytes.Equal(msg.Data, crypto.Keccak256([]byte("roundCount()"))[:4]):
		return make([]byte, 32), nil
	default:
		return nil, errors.New("unknown getter")
	}
}
func (*testNode) PendingCodeAt(context.Context, common.Address) ([]byte, error) {
	return []byte{1}, nil
}
func (n *testNode) PendingNonceAt(context.Context, common.Address) (uint64, error) {
	return n.nonce, nil
}
func (n *testNode) NonceAt(context.Context, common.Address, *big.Int) (uint64, error) {
	return n.confirmedNonce, nil
}
func (*testNode) SuggestGasPrice(context.Context) (*big.Int, error)             { return big.NewInt(10), nil }
func (*testNode) SuggestGasTipCap(context.Context) (*big.Int, error)            { return big.NewInt(1), nil }
func (*testNode) EstimateGas(context.Context, ethereum.CallMsg) (uint64, error) { return 60000, nil }
func (n *testNode) SendTransaction(_ context.Context, tx *types.Transaction) error {
	if n.beforeSend != nil {
		n.beforeSend(tx)
	}
	n.sends = append(n.sends, tx)
	return n.sendErr
}
func (n *testNode) TransactionByHash(_ context.Context, hash common.Hash) (*types.Transaction, bool, error) {
	if n.known {
		for _, tx := range n.sends {
			if tx.Hash() == hash {
				return tx, true, nil
			}
		}
	}
	return nil, false, ethereum.NotFound
}
func (n *testNode) TransactionReceipt(_ context.Context, hash common.Hash) (*types.Receipt, error) {
	if n.receipt != nil && n.receipt.TxHash == hash {
		return n.receipt, nil
	}
	return nil, ethereum.NotFound
}

type roundTest struct {
	path    string
	store   *storage.Store
	node    *testNode
	key     *ecdsa.PrivateKey
	address common.Address
	hash    common.Hash
}

func setupRound(t *testing.T) *roundTest {
	t.Helper()
	key, err := crypto.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "croupier.db")
	store, err := storage.Open(t.Context(), path)
	if err != nil {
		t.Fatal(err)
	}
	secret := secrets.Generate()
	f := &roundTest{path: path, store: store, key: key, address: common.HexToAddress("0x9876"), hash: secret.Hash(),
		node: &testNode{chain: 31337, nonce: 9, genesisTime: 1, owner: crypto.PubkeyToAddress(key.PublicKey)}}
	t.Cleanup(func() {
		if err := f.store.Close(); err != nil {
			t.Error(err)
		}
	})
	if err := store.SaveSecret(t.Context(), secret); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *roundTest) open(t *testing.T) (common.Hash, error) {
	t.Helper()
	opener, err := New(f.node, f.store, f.address, f.key)
	if err != nil {
		return common.Hash{}, err
	}
	return opener.Open(t.Context(), f.hash)
}

func TestOpenSavesSignedTransactionBeforeSending(t *testing.T) {
	f := setupRound(t)
	f.node.beforeSend = func(tx *types.Transaction) {
		saved, err := f.store.OpenRoundTransaction(t.Context(), f.hash)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := tx.MarshalBinary()
		if err != nil {
			t.Fatal(err)
		}
		genesis, err := f.node.HeaderByNumber(t.Context(), big.NewInt(0))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(saved.Raw, raw) || saved.Genesis != genesis.Hash() || saved.Nonce != tx.Nonce() {
			t.Fatal("transaction not persisted before send")
		}
	}
	hash, err := f.open(t)
	if err != nil || len(f.node.sends) != 1 {
		t.Fatalf("sent %d, err %v", len(f.node.sends), err)
	}
	tx := f.node.sends[0]
	data := append(crypto.Keccak256([]byte("openRound(bytes32)"))[:4:4], f.hash[:]...)
	if tx.Hash() != hash || tx.To() == nil || *tx.To() != f.address || tx.Value().Sign() != 0 || tx.Nonce() != f.node.nonce || !bytes.Equal(tx.Data(), data) {
		t.Fatal("wrong transaction for openRound")
	}
	sender, err := types.Sender(types.LatestSignerForChainID(big.NewInt(31337)), tx)
	if err != nil || sender != f.node.owner {
		t.Fatalf("unexpected signer %v, %v", sender, err)
	}
}

func TestOpenRetriesIdenticalTransactionAfterLostResponse(t *testing.T) {
	f := setupRound(t)
	f.node.sendErr = errors.New("response lost")
	if _, err := f.open(t); err == nil || len(f.node.sends) != 1 {
		t.Fatalf("sent %d, err %v", len(f.node.sends), err)
	}
	first := f.node.sends[0]
	if err := f.store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err := storage.Open(t.Context(), f.path)
	if err != nil {
		t.Fatal(err)
	}
	f.store = store
	f.node.nonce++
	f.node.sendErr = nil
	got, err := f.open(t)
	if err != nil || got != first.Hash() || len(f.node.sends) != 2 || f.node.sends[1].Hash() != first.Hash() {
		t.Fatalf("retry changed transaction: %v", err)
	}
	for _, status := range []uint64{types.ReceiptStatusSuccessful, types.ReceiptStatusFailed} {
		f.node.receipt = &types.Receipt{TxHash: got, Status: status, BlockNumber: big.NewInt(2), BlockHash: common.Hash{6}}
		_, err := f.open(t)
		if (err != nil) != (status == types.ReceiptStatusFailed) || len(f.node.sends) != 2 {
			t.Fatalf("receipt status %d, err %v", status, err)
		}
	}
}

func TestOpenRecognizesTransactionAcceptedWithSendError(t *testing.T) {
	f := setupRound(t)
	f.node.sendErr = errors.New("response lost")
	f.node.known = true
	hash, err := f.open(t)
	if err != nil || len(f.node.sends) != 1 || hash != f.node.sends[0].Hash() {
		t.Fatalf("accepted transaction: %v", err)
	}
}

func TestOpenStopsWhenAnotherCommitmentUsesPendingNonce(t *testing.T) {
	f := setupRound(t)
	f.node.sendErr = errors.New("response lost")
	if _, err := f.open(t); err == nil || len(f.node.sends) != 1 {
		t.Fatal("expected uncertain first send")
	}
	secret := secrets.Generate()
	if err := f.store.SaveSecret(t.Context(), secret); err != nil {
		t.Fatal(err)
	}
	f.hash = secret.Hash()
	f.node.sendErr = nil
	if _, err := f.open(t); err == nil || len(f.node.sends) != 1 {
		t.Fatal("sent a conflicting transaction")
	}
	if _, err := f.store.OpenRoundTransaction(t.Context(), f.hash); !errors.Is(err, sql.ErrNoRows) {
		t.Fatalf("unexpected record: %v", err)
	}
}

func TestOpenStopsOnMismatchedIdentityOrMissingSecret(t *testing.T) {
	for _, field := range []string{"chain", "key", "owner", "contract", "genesis", "secret"} {
		t.Run(field, func(t *testing.T) {
			f := setupRound(t)
			if _, err := f.open(t); err != nil {
				t.Fatal(err)
			}
			switch field {
			case "chain":
				f.node.chain = 1
			case "key":
				key, err := crypto.GenerateKey()
				if err != nil {
					t.Fatal(err)
				}
				f.key = key
				f.node.owner = crypto.PubkeyToAddress(key.PublicKey)
			case "owner":
				f.node.owner = common.Address{6}
			case "contract":
				f.address = common.Address{9}
			case "genesis":
				f.node.genesisTime++
			case "secret":
				f.hash = common.Hash{8}
			}
			if _, err := f.open(t); err == nil || len(f.node.sends) != 1 {
				t.Fatalf("sent despite changed %s: %v", field, err)
			}
		})
	}
}

func TestOpenRejectsDamagedOrUnrelatedStoredTransaction(t *testing.T) {
	for _, field := range []string{"bytes", "data", "nonce"} {
		t.Run(field, func(t *testing.T) {
			f := setupRound(t)
			data := append(crypto.Keccak256([]byte("openRound(bytes32)"))[:4:4], f.hash[:]...)
			if field == "data" {
				data[len(data)-1] ^= 1
			}
			tx := types.NewTx(&types.LegacyTx{To: &f.address, Nonce: f.node.nonce, Gas: 60000, GasPrice: big.NewInt(10), Data: data})
			signed, err := types.SignTx(tx, types.LatestSignerForChainID(big.NewInt(f.node.chain)), f.key)
			if err != nil {
				t.Fatal(err)
			}
			raw, err := signed.MarshalBinary()
			if err != nil {
				t.Fatal(err)
			}
			nonce := signed.Nonce()
			if field == "nonce" {
				nonce++
			}
			if field == "bytes" {
				raw = []byte{0xff}
			}
			genesis, err := f.node.HeaderByNumber(t.Context(), big.NewInt(0))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.store.SaveOpenRoundTransaction(t.Context(), f.hash, nonce, genesis.Hash(), raw); err != nil {
				t.Fatal(err)
			}
			if _, err := f.open(t); err == nil || len(f.node.sends) != 0 {
				t.Fatal("sent invalid stored transaction")
			}
		})
	}
}

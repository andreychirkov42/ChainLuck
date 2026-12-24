package rounds

import (
	"bytes"
	"context"
	"errors"
	"math/big"
	"strings"
	"testing"

	"github.com/andreychirkov42/ChainLuck/backend/internal/storage"
	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

const testRevealGas = 120000

type revealNode struct {
	*testNode
	commitment common.Hash
	status     byte
	deadline   int64
	opening    *types.Receipt
	estimates  int
	changeHead bool
}

func (n *revealNode) PendingNonceAt(ctx context.Context, address common.Address) (uint64, error) {
	if n.changeHead {
		n.genesisTime++
	}
	return n.testNode.PendingNonceAt(ctx, address)
}

func (n *revealNode) TransactionReceipt(ctx context.Context, hash common.Hash) (*types.Receipt, error) {
	if n.opening != nil && n.opening.TxHash == hash {
		return n.opening, nil
	}
	return n.testNode.TransactionReceipt(ctx, hash)
}

func (n *revealNode) EstimateGas(ctx context.Context, msg ethereum.CallMsg) (uint64, error) {
	n.estimates++
	return n.testNode.EstimateGas(ctx, msg)
}

func (n *revealNode) CallContract(ctx context.Context, m ethereum.CallMsg, block *big.Int) ([]byte, error) {
	if bytes.Equal(m.Data, crypto.Keccak256([]byte("roundCount()"))[:4]) {
		return common.BigToHash(big.NewInt(1)).Bytes(), nil
	}
	if len(m.Data) != 36 {
		return n.testNode.CallContract(ctx, m, block)
	}
	if bytes.Equal(m.Data[:4], crypto.Keccak256([]byte("commitments(uint256)"))[:4]) {
		return n.commitment.Bytes(), nil
	}
	fields := []int64{1, 100, 0, n.deadline, int64(n.status), 0, 0}
	if n.status == 0 {
		clear(fields)
	}
	var data []byte
	for _, field := range fields {
		data = append(data, common.BigToHash(big.NewInt(field)).Bytes()...)
	}
	return data, nil
}

func setupReveal(t *testing.T) (*roundTest, *revealNode, Opener) {
	t.Helper()
	f := setupRound(t)
	hash, err := f.open(t)
	if err != nil {
		t.Fatal(err)
	}
	header, err := f.node.HeaderByNumber(t.Context(), big.NewInt(1))
	if err != nil {
		t.Fatal(err)
	}
	log := &types.Log{Address: f.address, BlockNumber: 1, BlockHash: header.Hash(), TxHash: hash, Data: f.hash.Bytes(),
		Topics: []common.Hash{crypto.Keccak256Hash([]byte("RoundOpened(uint256,bytes32)")), common.BigToHash(big.NewInt(1))}}
	n := &revealNode{testNode: f.node, commitment: f.hash, status: 1, deadline: 301,
		opening: &types.Receipt{TxHash: hash, Status: 1, BlockNumber: big.NewInt(1), BlockHash: header.Hash(), Logs: []*types.Log{log}}}
	n.nonce++
	n.sends = nil
	o, err := New(n, f.store, f.address, f.key)
	if err != nil {
		t.Fatal(err)
	}
	return f, n, o
}

func TestRevealRetriesSavedBytesAfterLostResponse(t *testing.T) {
	f, n, o := setupReveal(t)
	ctx := t.Context()
	secret, err := f.store.Secret(ctx, f.hash)
	if err != nil {
		t.Fatal(err)
	}
	assertSavedBeforeSend(t, f, n)
	n.sendErr = errors.New("private-token")
	hash, err := o.Reveal(ctx, big.NewInt(1), testRevealGas)
	if err == nil || strings.Contains(err.Error(), "private-token") || len(n.sends) != 1 {
		t.Fatalf("uncertain send: %v", err)
	}
	want := append(crypto.Keccak256([]byte("reveal(uint256,bytes32)"))[:4:4], common.BigToHash(big.NewInt(1)).Bytes()...)
	want = append(want, secret[:]...)
	if !bytes.Equal(n.sends[0].Data(), want) || n.estimates != 0 || n.sends[0].Nonce() != 10 {
		t.Fatal("wrong calldata, nonce or unexpected gas estimate")
	}
	if err := f.store.Close(); err != nil {
		t.Fatal(err)
	}
	store, err := storage.Open(ctx, f.path)
	if err != nil {
		t.Fatal(err)
	}
	f.store = store
	o, err = New(n, store, f.address, f.key)
	if err != nil {
		t.Fatal(err)
	}
	n.sendErr = nil
	n.nonce++
	got, err := o.Reveal(ctx, big.NewInt(1), testRevealGas)
	if err != nil || got != hash || len(n.sends) != 2 || n.sends[1].Hash() != hash {
		t.Fatalf("retry changed transaction: %v", err)
	}
	n.status = 2
	n.receipt = &types.Receipt{Status: 1, TxHash: hash, BlockHash: n.opening.BlockHash, BlockNumber: big.NewInt(1)}
	if got, err := o.Reveal(ctx, big.NewInt(1), testRevealGas); err != nil || got != hash || len(n.sends) != 2 {
		t.Fatalf("confirmed retry: %v", err)
	}
}

func assertSavedBeforeSend(t *testing.T, f *roundTest, n *revealNode) {
	t.Helper()
	ctx := t.Context()
	n.beforeSend = func(tx *types.Transaction) {
		record, err := f.store.RevealTransaction(ctx, f.hash)
		raw, encodeErr := tx.MarshalBinary()
		if err != nil || encodeErr != nil || !bytes.Equal(raw, record.Raw) {
			t.Fatal("signature not saved before send")
		}
	}
}

package rounds

import (
	"context"
	"errors"
	"math/big"
	"testing"

	"github.com/andreychirkov42/ChainLuck/backend/internal/storage"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
)

func TestRevealRejectsUnconfirmedOrInactiveRound(t *testing.T) {
	cases := map[string]func(*revealNode){
		"none":             func(n *revealNode) { n.status = 0 },
		"settled":          func(n *revealNode) { n.status = 2 },
		"refunded":         func(n *revealNode) { n.status = 3 },
		"invalid deadline": func(n *revealNode) { n.deadline = 0 },
		"network":          func(n *revealNode) { n.chain = 1 },
		"owner":            func(n *revealNode) { n.owner = common.Address{4} },
		"genesis":          func(n *revealNode) { n.genesisTime++ },
		"missing":          func(n *revealNode) { n.opening = nil },
		"failed":           func(n *revealNode) { n.opening.Status = 0 },
		"removed":          func(n *revealNode) { n.opening.Logs[0].Removed = true },
		"log address":      func(n *revealNode) { n.opening.Logs[0].Address = common.Address{2} },
		"log round":        func(n *revealNode) { n.opening.Logs[0].Topics[1] = common.Hash{2} },
		"log hash":         func(n *revealNode) { n.opening.Logs[0].Data = []byte{2} },
		"log tx":           func(n *revealNode) { n.opening.Logs[0].TxHash = common.Hash{2} },
		"block": func(n *revealNode) {
			n.opening.Logs[0].BlockHash = common.Hash{9}
			n.opening.BlockHash = common.Hash{9}
		},
		"nonce":            func(n *revealNode) { n.nonce-- },
		"wrong commitment": func(n *revealNode) { n.commitment = common.Hash{9} },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			_, n, o := setupReveal(t)
			change(n)
			if _, err := o.Reveal(t.Context(), big.NewInt(1), testRevealGas); err == nil || len(n.sends) != 0 || n.estimates != 0 {
				t.Fatalf("unexpected send or estimate: %v", err)
			}
		})
	}
}

func TestRevealRejectsUnknownRoundAndMissingGasLimit(t *testing.T) {
	_, n, o := setupReveal(t)
	if _, err := o.Reveal(t.Context(), big.NewInt(2), testRevealGas); err == nil {
		t.Fatal("accepted unknown round")
	}
	if _, err := o.Reveal(t.Context(), big.NewInt(1), 0); err == nil || n.estimates != 0 || len(n.sends) != 0 {
		t.Fatal("accepted zero gas limit")
	}
}

func TestRevealChecksWithoutBroadcastAndHonorsCancellation(t *testing.T) {
	_, n, o := setupReveal(t)
	n.deadline = 2
	if err := o.CheckReveal(t.Context(), big.NewInt(1)); err != nil {
		t.Fatal(err)
	}
	if len(n.sends) != 0 || n.estimates != 0 {
		t.Fatal("check used secret in RPC")
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := o.Reveal(ctx, big.NewInt(1), testRevealGas); !errors.Is(err, context.Canceled) {
		t.Fatalf("error=%v", err)
	}
}

func TestRevealStopsOnInvalidDeadlineOrFailedReceipt(t *testing.T) {
	_, n, o := setupReveal(t)
	id := big.NewInt(1)
	hash, err := o.Reveal(t.Context(), id, testRevealGas)
	if err != nil {
		t.Fatal(err)
	}
	n.deadline = 0
	if _, err := o.Reveal(t.Context(), id, testRevealGas); err == nil || len(n.sends) != 1 {
		t.Fatal("sent again with invalid deadline")
	}
	n.deadline = 301
	n.receipt = &types.Receipt{TxHash: hash, BlockNumber: big.NewInt(1), BlockHash: n.opening.BlockHash, Status: 0}
	if _, err := o.Reveal(t.Context(), id, testRevealGas); err == nil || len(n.sends) != 1 {
		t.Fatal("sent again after failure")
	}
}
func TestRevealRejectsCorruptSavedBytes(t *testing.T) {
	f, n, o := setupReveal(t)
	genesis, err := n.HeaderByNumber(t.Context(), big.NewInt(0))
	if err != nil {
		t.Fatal(err)
	}
	record := storage.RoundTransaction{Nonce: 10, Genesis: genesis.Hash(), Raw: []byte{1}}
	if _, err := f.store.SaveRevealTransaction(t.Context(), f.hash, record); err != nil {
		t.Fatal(err)
	}
	if _, err := o.Reveal(t.Context(), big.NewInt(1), testRevealGas); err == nil || len(n.sends) != 0 {
		t.Fatal("sent damaged transaction")
	}
}

func TestRevealRequiresCanonicalReceiptAndSettledBet(t *testing.T) {
	_, n, o := setupReveal(t)
	ctx := t.Context()
	id := big.NewInt(1)
	hash, err := o.Reveal(ctx, id, testRevealGas)
	if err != nil {
		t.Fatal(err)
	}
	n.receipt = &types.Receipt{TxHash: hash, BlockNumber: big.NewInt(1), BlockHash: n.opening.BlockHash, Status: 1}
	if _, err := o.Reveal(ctx, id, testRevealGas); err == nil {
		t.Fatal("accepted active bet as settled")
	}
	n.status = 2
	n.receipt.BlockHash = common.Hash{6}
	if _, err := o.Reveal(ctx, id, testRevealGas); err == nil {
		t.Fatal("accepted stale receipt")
	}
	if len(n.sends) != 1 {
		t.Fatal("sent again")
	}
}

func TestRevealStopsIfHeadChangesDuringPreparation(t *testing.T) {
	_, n, o := setupReveal(t)
	n.changeHead = true
	if _, err := o.Reveal(t.Context(), big.NewInt(1), testRevealGas); err == nil || len(n.sends) != 0 {
		t.Fatal("broadcast despite changed head")
	}
}

package casino

import (
	"bytes"
	"context"
	"errors"
	"math/big"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
)

func betReply() []byte {
	data := common.LeftPadBytes(common.HexToAddress("0x1234").Bytes(), 32)
	data = append(data, new(big.Int).Lsh(big.NewInt(1), 200).FillBytes(make([]byte, 32))...)
	data = append(data, make([]byte, 32)...)
	data = append(data, common.LeftPadBytes(big.NewInt(1800000300).Bytes(), 32)...)
	data = append(data, common.LeftPadBytes([]byte{1}, 32)...)
	return append(data, make([]byte, 64)...)
}
func TestBetReadsCommitmentAndStateOnSameBlock(t *testing.T) {
	round := new(big.Int).Lsh(big.NewInt(1), 200)
	block := big.NewInt(42)
	hash := common.HexToHash("0xc1")
	calls := 0
	client := callerFunc(func(_ context.Context, msg ethereum.CallMsg, at *big.Int) ([]byte, error) {
		calls++
		if at.Cmp(block) != 0 || len(msg.Data) != 36 || new(big.Int).SetBytes(msg.Data[4:]).Cmp(round) != 0 {
			t.Fatal("wrong round or block")
		}
		if bytes.Equal(msg.Data[:4], selector("commitments(uint256)")) {
			return hash.Bytes(), nil
		}
		if !bytes.Equal(msg.Data[:4], selector("bets(uint256)")) {
			t.Fatal("wrong getter")
		}
		return betReply(), nil
	})
	contract, err := New(client, common.HexToAddress("0x9876"))
	if err != nil {
		t.Fatal(err)
	}
	bet, err := contract.Bet(t.Context(), round, block)
	if err != nil || calls != 2 || bet.Commitment != hash || bet.Status != BetActive || bet.Player != common.HexToAddress("0x1234") ||
		bet.Amount.Cmp(round) != 0 || bet.Deadline.Cmp(big.NewInt(1800000300)) != 0 || bet.PlayerSeed != (common.Hash{}) {
		t.Fatalf("bet=%+v calls=%d err=%v", bet, calls, err)
	}
}
func TestBetRejectsInvalidInputBeforeRPC(t *testing.T) {
	contract, err := New(callerFunc(func(context.Context, ethereum.CallMsg, *big.Int) ([]byte, error) {
		t.Error("unexpected RPC")
		return nil, nil
	}), common.HexToAddress("0x9876"))
	if err != nil {
		t.Fatal(err)
	}
	for _, args := range [][2]*big.Int{{nil, big.NewInt(0)}, {big.NewInt(0), big.NewInt(0)}, {big.NewInt(-1), big.NewInt(0)},
		{new(big.Int).Lsh(big.NewInt(1), 256), big.NewInt(0)}, {big.NewInt(1), nil}, {big.NewInt(1), big.NewInt(-1)}} {
		if _, err := contract.Bet(t.Context(), args[0], args[1]); err == nil {
			t.Fatal("accepted invalid input")
		}
	}
}
func TestBetRejectsMalformedStateWithoutPartialResult(t *testing.T) {
	for _, name := range []string{"unknown round", "short", "extra", "status", "player", "amount", "deadline", "none fields", "rpc"} {
		t.Run(name, func(t *testing.T) {
			client := callerFunc(func(_ context.Context, msg ethereum.CallMsg, _ *big.Int) ([]byte, error) {
				if bytes.Equal(msg.Data[:4], selector("commitments(uint256)")) {
					if name == "unknown round" {
						return make([]byte, 32), nil
					}
					return common.HexToHash("0xc1").Bytes(), nil
				}
				data := betReply()
				switch name {
				case "short":
					return data[:len(data)-1], nil
				case "extra":
					return append(data, make([]byte, 32)...), nil
				case "status":
					data[159] = 4
				case "player":
					clear(data[:32])
				case "amount":
					clear(data[32:64])
				case "deadline":
					clear(data[96:128])
				case "none fields":
					data[159] = 0
				case "rpc":
					return nil, errors.New("private-token")
				}
				return data, nil
			})
			contract, err := New(client, common.HexToAddress("0x9876"))
			if err != nil {
				t.Fatal(err)
			}
			bet, err := contract.Bet(t.Context(), big.NewInt(1), big.NewInt(42))
			if err == nil || bet != (BetState{}) || strings.Contains(err.Error(), "private-token") {
				t.Fatalf("bet=%+v err=%v", bet, err)
			}
		})
	}
}
func TestBetAllowsOpenRoundWithoutBet(t *testing.T) {
	client := callerFunc(func(_ context.Context, msg ethereum.CallMsg, _ *big.Int) ([]byte, error) {
		if bytes.Equal(msg.Data[:4], selector("commitments(uint256)")) {
			return common.HexToHash("0xc1").Bytes(), nil
		}
		return make([]byte, 224), nil
	})
	contract, err := New(client, common.HexToAddress("0x9876"))
	if err != nil {
		t.Fatal(err)
	}
	bet, err := contract.Bet(t.Context(), big.NewInt(1), big.NewInt(0))
	if err != nil || bet.Status != BetNone || bet.Amount.Sign() != 0 {
		t.Fatalf("bet=%+v err=%v", bet, err)
	}
}

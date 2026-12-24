package casino

import (
	"context"
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum"
	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

func paymentLog(name string, round bool) types.Log {
	log := roundLog()
	log.Index = 3
	log.Topics = []common.Hash{crypto.Keccak256Hash([]byte(name + "(address,uint256)")), common.HexToHash("0x5678")}
	if round {
		log.Topics = []common.Hash{crypto.Keccak256Hash([]byte(name + "(uint256,address,uint256)")), common.BigToHash(big.NewInt(7)), common.HexToHash("0x5678")}
	}
	log.Data = common.BigToHash(big.NewInt(123)).Bytes()
	return log
}

func settlementLog() types.Log {
	log := paymentLog("RoundSettled", true)
	log.Topics[0] = crypto.Keccak256Hash([]byte("RoundSettled(uint256,address,bytes32,uint256,uint8,uint8)"))
	log.Data = make([]byte, 32)
	for _, value := range []int64{0, 2, 7} {
		log.Data = append(log.Data, common.BigToHash(big.NewInt(value)).Bytes()...)
	}
	return log
}

func TestReadEventsDecodesSettlementAndMoneyMovement(t *testing.T) {
	for _, name := range []string{"RoundSettled", "BetRefunded", "Deposited", "Withdrawn", "Funded"} {
		t.Run(name, func(t *testing.T) {
			log := paymentLog(name, name == "BetRefunded")
			if name == "RoundSettled" {
				log = settlementLog()
			}
			reader, err := NewEventReader(filterFunc(func(context.Context, ethereum.FilterQuery) ([]types.Log, error) { return []types.Log{log}, nil }), log.Address)
			if err != nil {
				t.Fatal(err)
			}
			events, err := reader.Read(t.Context(), 8, 8)
			if err != nil || len(events) != 1 || events[0].Name != name || events[0].Player != common.HexToAddress("0x5678") {
				t.Fatalf("events=%v err=%v", events, err)
			}
			if name == "RoundSettled" {
				if events[0].Payout.Sign() != 0 || events[0].Game != 2 || events[0].Result != 7 || events[0].Secret != (common.Hash{}) {
					t.Fatalf("settlement=%+v", events[0])
				}
			} else if events[0].Amount.Cmp(big.NewInt(123)) != 0 {
				t.Fatal("wrong amount")
			}
			if name != "RoundSettled" && name != "BetRefunded" && events[0].RoundID != nil {
				t.Fatal("money movement has round")
			}
		})
	}
}

func TestGameChoiceValidationRejectsWrongPairAndUnknownEnums(t *testing.T) {
	for game := uint8(0); game < 3; game++ {
		for choice := uint8(0); choice < 8; choice++ {
			want := game == 0 && choice <= 1 || game == 1 && choice >= 2 && choice <= 4 || game == 2 && choice >= 5
			if ValidGameChoice(game, choice) != want {
				t.Fatalf("game=%d choice=%d", game, choice)
			}
		}
	}
	if ValidGameChoice(3, 0) || ValidGameChoice(0, 8) {
		t.Fatal("accepted unknown enum")
	}
}

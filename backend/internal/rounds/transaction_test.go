package rounds

import (
	"math/big"
	"testing"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/core/types"
	"github.com/ethereum/go-ethereum/crypto"
)

func TestOpenRejectsStoredTransactionWithWrongSignatureOrDestination(t *testing.T) {
	for _, field := range []string{"chain", "unprotected", "signature", "sender", "recipient", "creation", "value"} {
		t.Run(field, func(t *testing.T) {
			f := setupRound(t)
			tx := changedTransaction(t, f, field)
			raw, err := tx.MarshalBinary()
			if err != nil {
				t.Fatal(err)
			}
			genesis, err := f.node.HeaderByNumber(t.Context(), big.NewInt(0))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := f.store.SaveOpenRoundTransaction(t.Context(), f.hash, tx.Nonce(), genesis.Hash(), raw); err != nil {
				t.Fatal(err)
			}
			if hash, err := f.open(t); err == nil || hash != (common.Hash{}) || len(f.node.sends) != 0 {
				t.Fatalf("accepted %s transaction: hash=%s, error=%v", field, hash, err)
			}
		})
	}
}

func changedTransaction(t *testing.T, f *roundTest, field string) *types.Transaction {
	t.Helper()
	data := append(crypto.Keccak256([]byte("openRound(bytes32)"))[:4:4], f.hash[:]...)
	call := &types.LegacyTx{To: &f.address, Nonce: f.node.nonce, Gas: 60000, GasPrice: big.NewInt(10), Data: data}
	chainID, key := big.NewInt(f.node.chain), f.key
	switch field {
	case "chain":
		chainID = big.NewInt(1)
	case "sender":
		var err error
		key, err = crypto.GenerateKey()
		if err != nil {
			t.Fatal(err)
		}
	case "recipient":
		address := common.HexToAddress("0x1111")
		call.To = &address
	case "creation":
		call.To = nil
	case "value":
		call.Value = big.NewInt(1)
	}
	var signer types.Signer = types.LatestSignerForChainID(chainID)
	if field == "unprotected" {
		signer = types.HomesteadSigner{}
	}
	var tx *types.Transaction
	var err error
	if field == "signature" {
		tx, err = types.NewTx(call).WithSignature(signer, make([]byte, crypto.SignatureLength))
	} else {
		tx, err = types.SignTx(types.NewTx(call), signer, key)
	}
	if err != nil {
		t.Fatal(err)
	}
	return tx
}

package secrets

import (
	"crypto/rand"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

const Size = 32

type Secret [Size]byte

func Generate() Secret {
	var secret Secret
	rand.Read(secret[:])
	return secret
}

func (secret Secret) Hash() common.Hash {
	return crypto.Keccak256Hash(secret[:])
}

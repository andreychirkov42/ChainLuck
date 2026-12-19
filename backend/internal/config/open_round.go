package config

import (
	"crypto/ecdsa"
	"errors"
	"os"
	"strings"

	"github.com/ethereum/go-ethereum/common"
	"github.com/ethereum/go-ethereum/crypto"
)

type OpenRound struct {
	RPCURL  string
	DBPath  string
	Address common.Address
	Key     *ecdsa.PrivateKey
}

func LoadOpenRound() (OpenRound, error) {
	base, err := Load()
	if err != nil {
		return OpenRound{}, err
	}
	address, err := loadContractAddress()
	if err != nil {
		return OpenRound{}, err
	}
	value := strings.TrimPrefix(os.Getenv("CROUPIER_PRIVATE_KEY"), "0x")
	key, err := crypto.HexToECDSA(value)
	if err != nil {
		return OpenRound{}, errors.New("CROUPIER_PRIVATE_KEY должен содержать корректный приватный ключ")
	}
	return OpenRound{RPCURL: base.RPCURL, DBPath: base.DBPath, Address: address, Key: key}, nil
}

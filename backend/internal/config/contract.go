package config

import (
	"errors"
	"os"

	"github.com/ethereum/go-ethereum/common"
)

type Contract struct {
	RPCURL  string
	Address common.Address
}

func LoadContract() (Contract, error) {
	rpcURL, err := loadRPCURL()
	if err != nil {
		return Contract{}, err
	}
	value := os.Getenv("CASINO_ADDRESS")
	if !common.IsHexAddress(value) || common.HexToAddress(value) == (common.Address{}) {
		return Contract{}, errors.New("CASINO_ADDRESS должен содержать ненулевой адрес контракта")
	}
	return Contract{RPCURL: rpcURL, Address: common.HexToAddress(value)}, nil
}

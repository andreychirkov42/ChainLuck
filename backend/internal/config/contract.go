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
	address, err := loadContractAddress()
	if err != nil {
		return Contract{}, err
	}
	return Contract{RPCURL: rpcURL, Address: address}, nil
}

func loadContractAddress() (common.Address, error) {
	value := os.Getenv("CASINO_ADDRESS")
	if !common.IsHexAddress(value) || common.HexToAddress(value) == (common.Address{}) {
		return common.Address{}, errors.New("CASINO_ADDRESS должен содержать ненулевой адрес контракта")
	}
	return common.HexToAddress(value), nil
}

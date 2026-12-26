package config

import (
	"errors"
	"os"
	"strconv"
)

const MinRevealGas uint64 = 120000
const MaxRevealGas uint64 = 3000000
const MaxPoolSize = 100

type Worker struct {
	PoolSize int
	GasLimit uint64
}

func LoadWorker() (Worker, error) {
	pool, err := workerNumber("POOL_SIZE", 10, 1, MaxPoolSize)
	if err != nil {
		return Worker{}, err
	}
	gas, err := workerNumber("REVEAL_GAS_LIMIT", 300000, MinRevealGas, MaxRevealGas)
	if err != nil {
		return Worker{}, err
	}
	if pool > MaxPoolSize {
		return Worker{}, errors.New("POOL_SIZE превышает 100")
	}
	return Worker{PoolSize: int(pool), GasLimit: gas}, nil
}

func workerNumber(name string, fallback, minValue, maxValue uint64) (uint64, error) {
	value := os.Getenv(name)
	if value == "" {
		return fallback, nil
	}
	number, err := strconv.ParseUint(value, 10, 64)
	if err != nil || number < minValue || number > maxValue || strconv.FormatUint(number, 10) != value {
		return 0, errors.New(name + " содержит недопустимое значение")
	}
	return number, nil
}

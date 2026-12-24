package httpapi

import (
	"errors"
	"math"
	"net/url"
	"strconv"
	"strings"

	"github.com/andreychirkov42/ChainLuck/backend/internal/storage"
	"github.com/ethereum/go-ethereum/common"
)

const defaultBetLimit = 20

var errBetQuery = errors.New("неверные параметры истории ставок")

type betRequest struct {
	storage.BetQuery
	hasThrough bool
}

func parseBetQuery(raw string) (betRequest, error) {
	values, err := url.ParseQuery(raw)
	if err != nil {
		return betRequest{}, errBetQuery
	}
	for key, items := range values {
		if len(items) != 1 || key != "player" && key != "limit" && key != "offset" && key != "to_block" {
			return betRequest{}, errBetQuery
		}
	}
	player := values.Get("player")
	if len(player) != 2+2*common.AddressLength || !strings.HasPrefix(player, "0x") || !common.IsHexAddress(player) || common.HexToAddress(player) == (common.Address{}) {
		return betRequest{}, errors.New("player должен быть ненулевым адресом из 0x и 40 шестнадцатеричных цифр")
	}
	limit, err := betNumber(values, "limit", defaultBetLimit, storage.MaxBetLimit)
	if err != nil || limit == 0 || limit > storage.MaxBetLimit {
		return betRequest{}, errBetQuery
	}
	offset, err := betNumber(values, "offset", 0, storage.MaxBetOffset)
	if err != nil || offset > storage.MaxBetOffset {
		return betRequest{}, errBetQuery
	}
	through, err := betNumber(values, "to_block", 0, math.MaxInt64)
	if err != nil {
		return betRequest{}, errBetQuery
	}
	_, hasThrough := values["to_block"]
	return betRequest{BetQuery: storage.BetQuery{Player: common.HexToAddress(player), Limit: int(limit), Offset: int(offset), Through: through}, hasThrough: hasThrough}, nil
}

func betNumber(values url.Values, name string, fallback, maxValue uint64) (uint64, error) {
	items, exists := values[name]
	if !exists {
		return fallback, nil
	}
	number, err := strconv.ParseUint(items[0], 10, 64)
	if err != nil || number > maxValue {
		return 0, errBetQuery
	}
	return number, nil
}

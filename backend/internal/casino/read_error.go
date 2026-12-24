package casino

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"

	"github.com/ethereum/go-ethereum/rpc"
)

var ErrReadRequest = errors.New("временная ошибка чтения узла")

func ReadError(ctx context.Context, operation string, cause error) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("%s: %w", operation, err)
	}
	var networkError *net.OpError
	var dnsError *net.DNSError
	var response rpc.HTTPError
	isTemporary := errors.Is(cause, io.EOF) || errors.Is(cause, io.ErrUnexpectedEOF) || errors.Is(cause, context.DeadlineExceeded) ||
		errors.As(cause, &networkError) || errors.As(cause, &dnsError)
	if errors.As(cause, &response) {
		const maxServerError = 599
		isTemporary = response.StatusCode == http.StatusRequestTimeout || response.StatusCode == http.StatusTooManyRequests ||
			response.StatusCode >= http.StatusInternalServerError && response.StatusCode <= maxServerError
	}
	if isTemporary {
		return fmt.Errorf("%s: %w", operation, ErrReadRequest)
	}
	return errors.New(operation + ": ошибка запроса к узлу")
}

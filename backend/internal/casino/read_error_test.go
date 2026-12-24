package casino

import (
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"strings"
	"testing"

	"github.com/ethereum/go-ethereum/rpc"
)

func TestReadErrorRetriesTransportFailuresWithoutExposingDetails(t *testing.T) {
	cases := []struct {
		err   error
		retry bool
	}{
		{&net.OpError{Op: "read", Net: "tcp", Err: errors.New("private-token")}, true},
		{fmt.Errorf("private-token: %w", io.EOF), true},
		{io.ErrUnexpectedEOF, true},
		{rpc.HTTPError{StatusCode: 503, Body: []byte("private-token")}, true},
		{rpc.HTTPError{StatusCode: 429, Body: []byte("private-token")}, true},
		{rpc.HTTPError{StatusCode: 401, Body: []byte("private-token")}, false},
		{errors.New("private-token execution reverted"), false},
		{&url.Error{Op: "Post", URL: "https://private-token", Err: x509.UnknownAuthorityError{}}, false},
	}
	for _, item := range cases {
		err := ReadError(t.Context(), "чтение ставки", item.err)
		if errors.Is(err, ErrReadRequest) != item.retry || strings.Contains(err.Error(), "private-token") {
			t.Fatalf("error=%v retry=%v", err, item.retry)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := ReadError(ctx, "чтение", io.EOF); !errors.Is(err, context.Canceled) {
		t.Fatalf("error=%v", err)
	}
}

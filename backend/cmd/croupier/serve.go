package main

import (
	"context"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"time"

	"github.com/andreychirkov42/ChainLuck/backend/internal/config"
	"github.com/andreychirkov42/ChainLuck/backend/internal/httpapi"
	"github.com/andreychirkov42/ChainLuck/backend/internal/storage"
	"github.com/ethereum/go-ethereum/ethclient"
)

func runServe() error {
	address, err := config.LoadHTTPAddress()
	if err != nil {
		return err
	}
	origin, err := config.LoadFrontendOrigin()
	if err != nil {
		return err
	}
	cfg, err := config.LoadContract()
	if err != nil {
		return err
	}
	path, err := config.LoadDBPath()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	startup, cancel := context.WithTimeout(ctx, rpcTimeout)
	defer cancel()
	client, err := ethclient.DialContext(startup, cfg.RPCURL)
	if err != nil {
		return errors.New("подключение к узлу: ошибка запроса к узлу")
	}
	defer client.Close()
	store, err := storage.Open(startup, path)
	if err != nil {
		return err
	}
	listenerConfig := net.ListenConfig{}
	listener, err := listenerConfig.Listen(startup, "tcp", address)
	if err != nil {
		return errors.Join(err, store.Close())
	}
	cancel()
	slog.Info("HTTP API запущен", "address", listener.Addr().String())
	handler := httpapi.WithCORS(httpapi.NewHandler(client, store, cfg.Address), origin)
	return errors.Join(serveHTTP(ctx, listener, handler), store.Close())
}

func serveHTTP(ctx context.Context, listener net.Listener, handler http.Handler) error {
	const writeTimeout = 10 * time.Second
	const idleTimeout = 30 * time.Second
	const maxHeaderBytes = 8 << 10
	server := &http.Server{Handler: handler, ReadHeaderTimeout: rpcTimeout, ReadTimeout: rpcTimeout,
		WriteTimeout: writeTimeout, IdleTimeout: idleTimeout, MaxHeaderBytes: maxHeaderBytes,
		BaseContext: func(net.Listener) context.Context { return ctx }}
	done := make(chan error, 1)
	go func() { done <- server.Serve(listener) }()
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), rpcTimeout)
	defer cancel()
	err := server.Shutdown(shutdown)
	if err != nil {
		err = errors.Join(err, server.Close())
	}
	serveErr := <-done
	if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
		return errors.Join(err, serveErr)
	}
	return err
}

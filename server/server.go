package server

import (
	"andrewka/chat/broadcaster"
	"context"
	"crypto/tls"
	"fmt"
	"log"
	"net"
	"sync"
)

func Run(ctx context.Context, cfg Config) error {
	if err := cfg.Validate(); err != nil {
		return err
	}

	listener, err := newListener(cfg)
	if err != nil {
		return err
	}
	log.Printf("Сервер слушает %s (TLS=%t)", listener.Addr(), !cfg.NoTLS)

	return serve(ctx, listener, cfg.Timeouts.withDefaults())
}

const maxConnections = 256

func serve(parent context.Context, listener net.Listener, timeouts Timeouts) error {
	ctx, cancel := context.WithCancel(parent)
	closeListener := context.AfterFunc(ctx, func() { listener.Close() })
	b := broadcaster.New()
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() { defer close(done); b.Serve(stop) }()
	var handlers sync.WaitGroup
	defer func() {
		closeListener()
		cancel()
		listener.Close()
		handlers.Wait()
		close(stop)
		<-done
	}()
	slots := make(chan struct{}, maxConnections)
	for {
		conn, err := listener.Accept()
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			return err
		}
		select {
		case slots <- struct{}{}:
			handlers.Add(1)
			go func() {
				defer handlers.Done()
				defer func() { <-slots }()
				handleConn(ctx, conn, b, timeouts)
			}()
		default:
			conn.Close()
		}
	}
}

func newListener(cfg Config) (net.Listener, error) {
	if cfg.NoTLS {
		return net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", cfg.Port))
	}
	addr := fmt.Sprintf(":%d", cfg.Port)
	cert, err := tls.LoadX509KeyPair(cfg.CertFile, cfg.KeyFile)
	if err != nil {
		return nil, err
	}
	tlsConfig := tls.Config{Certificates: []tls.Certificate{cert}}
	return tls.Listen("tcp", addr, &tlsConfig)
}

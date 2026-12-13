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

func Run(ctx context.Context, port uint, certFile, keyFile string, noTLS bool) error {
	listener, err := newListener(port, certFile, keyFile, noTLS)
	if err != nil {
		return err
	}
	log.Printf("Сервер слушает %s (TLS=%t)", listener.Addr(), !noTLS)

	return serve(ctx, listener)
}

const maxConnections = 256

func serve(parent context.Context, listener net.Listener) error {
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
				handleConn(ctx, conn, b)
			}()
		default:
			conn.Close()
		}
	}
}

func newListener(port uint, certFile, keyFile string, noTLS bool) (net.Listener, error) {
	if noTLS {
		if certFile != "" || keyFile != "" {
			return nil, fmt.Errorf("флаг -no-tls несовместим с -cert-file и -key-file")
		}
		return net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", port))
	}
	if certFile == "" || keyFile == "" {
		return nil, fmt.Errorf("для TLS укажите -cert-file и -key-file, для локального запуска без TLS используйте -no-tls")
	}
	addr := fmt.Sprintf(":%d", port)
	cert, err := tls.LoadX509KeyPair(certFile, keyFile)
	if err != nil {
		return nil, err
	}
	config := tls.Config{Certificates: []tls.Certificate{cert}}
	return tls.Listen("tcp", addr, &config)
}

package server

import (
	"andrewka/chat/broadcaster"
	"crypto/tls"
	"fmt"
	"log"
	"net"
)

func Run(port uint, certFile, keyFile string, noTLS bool) {
	listener, err := newListener(port, certFile, keyFile, noTLS)
	if err != nil {
		log.Fatal(err)
	}
	log.Printf("Сервер слушает %s (TLS=%t)", listener.Addr(), !noTLS)

	b := broadcaster.New()
	go b.Serve()

	for {
		conn, err := listener.Accept()
		if err != nil {
			log.Print(err)
			continue
		}
		go handleConn(conn, b)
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

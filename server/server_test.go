package server

import (
	"net"
	"testing"
)

func TestLocalListener(t *testing.T) {
	l, err := newListener(Config{NoTLS: true})
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if !l.Addr().(*net.TCPAddr).IP.IsLoopback() {
		t.Fatalf("expected loopback, got %s", l.Addr())
	}
}

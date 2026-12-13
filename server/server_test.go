package server

import (
	"net"
	"testing"
)

func TestLocalListener(t *testing.T) {
	l, err := newListener(0, "", "", true)
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	if !l.Addr().(*net.TCPAddr).IP.IsLoopback() {
		t.Fatalf("expected loopback, got %s", l.Addr())
	}
}

func TestInvalidTLSOptions(t *testing.T) {
	for _, tc := range []struct {
		cert, key string
		noTLS     bool
	}{
		{"", "", false},
		{"cert", "", true},
		{"", "key", true},
		{"cert", "key", true},
	} {
		if l, err := newListener(0, tc.cert, tc.key, tc.noTLS); err == nil {
			l.Close()
			t.Errorf("unexpected listener for %+v", tc)
		}
	}
}

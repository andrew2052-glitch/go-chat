package server

import (
	"testing"
	"time"
)

func TestConfigValidate(t *testing.T) {
	for _, tc := range []struct {
		name    string
		cfg     Config
		wantErr bool
	}{
		{"negative connection limit", Config{NoTLS: true, MaxConnections: -1}, true},
		{"negative line limit", Config{NoTLS: true, Connection: ConnectionConfig{MaxLineBytes: -1}}, true},
		{"automatic port", Config{NoTLS: true}, false},
		{"highest port", Config{Port: 65535, NoTLS: true}, false},
		{"port out of range", Config{Port: 65536, NoTLS: true}, true},
		{"TLS with both paths", Config{Port: 8000, CertFile: "cert", KeyFile: "key"}, false},
		{"TLS without paths", Config{}, true},
		{"TLS without key", Config{CertFile: "cert"}, true},
		{"TLS without certificate", Config{KeyFile: "key"}, true},
		{"certificate without TLS", Config{NoTLS: true, CertFile: "cert"}, true},
		{"key without TLS", Config{NoTLS: true, KeyFile: "key"}, true},
		{"both paths without TLS", Config{NoTLS: true, CertFile: "cert", KeyFile: "key"}, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.cfg.Validate(); (err != nil) != tc.wantErr {
				t.Fatalf("Validate() error = %v, wantErr %t", err, tc.wantErr)
			}
		})
	}
}

func TestConfigDefaults(t *testing.T) {
	want := DefaultConfig()
	want.Connection.Timeouts.Idle = time.Second
	cfg := Config{Port: 8000}
	cfg.Connection.Timeouts.Idle = time.Second
	got := cfg.withDefaults()
	if got != want {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestNegativeTimeouts(t *testing.T) {
	for _, timeouts := range []Timeouts{{Handshake: -1}, {Name: -1}, {Idle: -1}, {Write: -1}} {
		cfg := Config{NoTLS: true, Connection: ConnectionConfig{Timeouts: timeouts}}
		if cfg.Validate() == nil {
			t.Errorf("accepted %+v", timeouts)
		}
	}
}

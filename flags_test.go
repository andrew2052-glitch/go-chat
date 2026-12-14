package main

import (
	"andrewka/chat/server"
	"flag"
	"strings"
	"testing"
	"time"
)

type testEnv map[string]string

func (env testEnv) lookup(key string) (string, bool) {
	value, ok := env[key]
	return value, ok
}

func TestParseFlags(t *testing.T) {
	cfg, err := parseConfig([]string{
		"-port=0", "-no-tls", "-max-connections=42", "-max-line-bytes=4096",
		"-handshake-timeout=2s", "-name-timeout=1m", "-idle-timeout=2m30s", "-write-timeout=500ms",
	}, testEnv{}.lookup)
	if err != nil {
		t.Fatal(err)
	}
	want := server.Config{
		NoTLS: true, MaxConnections: 42,
		Connection: server.ConnectionConfig{
			MaxLineBytes: 4096,
			Timeouts:     server.Timeouts{Handshake: 2 * time.Second, Name: time.Minute, Idle: 150 * time.Second, Write: 500 * time.Millisecond},
		},
	}
	if cfg != want {
		t.Fatalf("got %+v, want %+v", cfg, want)
	}

	cfg, err = parseConfig([]string{"-cert-file", "cert.pem", "-key-file", "key.pem"}, testEnv{}.lookup)
	want = server.DefaultConfig()
	want.CertFile, want.KeyFile = "cert.pem", "key.pem"
	if err != nil || cfg != want {
		t.Fatalf("got %+v, %v, want %+v", cfg, err, want)
	}
}

func TestParseFlagsErrors(t *testing.T) {
	if _, err := parseConfig([]string{"-h"}, testEnv{}.lookup); err != flag.ErrHelp {
		t.Fatalf("expected help, got %v", err)
	}
	for _, arg := range []string{"-unknown", "-idle-timeout=5", "-max-connections=many"} {
		if _, err := parseConfig([]string{arg}, testEnv{}.lookup); err == nil {
			t.Errorf("accepted %q", arg)
		}
	}
}

func TestEnvironment(t *testing.T) {
	env := testEnv{
		"CHAT_PORT": "9000", "CHAT_CERT_FILE": "cert.pem", "CHAT_KEY_FILE": "key.pem",
		"CHAT_MAX_CONNECTIONS": "12", "CHAT_MAX_LINE_BYTES": "1024",
		"CHAT_HANDSHAKE_TIMEOUT": "5s", "CHAT_NAME_TIMEOUT": "20s",
		"CHAT_IDLE_TIMEOUT": "2m30s", "CHAT_WRITE_TIMEOUT": "500ms",
	}
	got, err := parseConfig(nil, env.lookup)
	want := server.Config{
		Port: 9000, CertFile: "cert.pem", KeyFile: "key.pem", MaxConnections: 12,
		Connection: server.ConnectionConfig{
			MaxLineBytes: 1024,
			Timeouts:     server.Timeouts{Handshake: 5 * time.Second, Name: 20 * time.Second, Idle: 150 * time.Second, Write: 500 * time.Millisecond},
		},
	}
	if err != nil || got != want {
		t.Fatalf("got %+v, %v; want %+v", got, err, want)
	}
}

func TestConfigPriority(t *testing.T) {
	env := testEnv{"CHAT_NO_TLS": "true", "CHAT_PORT": "invalid", "CHAT_IDLE_TIMEOUT": "1m"}
	got, err := parseConfig([]string{"-port=0", "-idle-timeout=5m"}, env.lookup)
	want := server.DefaultConfig()
	want.Port = 0
	want.NoTLS = true
	if err != nil || got != want {
		t.Fatalf("got %+v, %v; want %+v", got, err, want)
	}
}

func TestInvalidEnvironment(t *testing.T) {
	for key, value := range (testEnv{"CHAT_PORT": "", "CHAT_NO_TLS": "maybe", "CHAT_NAME_TIMEOUT": "10", "CHAT_MAX_CONNECTIONS": "bad"}) {
		env := testEnv{key: value}
		if _, err := parseConfig(nil, env.lookup); err == nil || !strings.Contains(err.Error(), key) {
			t.Errorf("expected error naming %s, got %v", key, err)
		}
	}
}

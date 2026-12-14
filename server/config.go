package server

import (
	"errors"
	"time"
)

// Timeouts limits individual connection operations. Zero fields use the defaults.
type Timeouts struct {
	Handshake time.Duration
	Name      time.Duration
	Idle      time.Duration
	Write     time.Duration
}

// ConnectionConfig groups settings for a single client connection.
type ConnectionConfig struct {
	Timeouts     Timeouts
	MaxLineBytes int // Includes the line ending. Zero uses the default.
}

// Config defines the chat server settings.
type Config struct {
	Port           uint
	CertFile       string
	KeyFile        string
	NoTLS          bool
	MaxConnections int // Zero uses the default.
	Connection     ConnectionConfig
}

// DefaultConfig returns the server defaults. TLS requires a certificate and key.
func DefaultConfig() Config {
	return Config{
		Port:           8000,
		MaxConnections: 256,
		Connection: ConnectionConfig{
			MaxLineBytes: 64 * 1024,
			Timeouts: Timeouts{
				Handshake: 10 * time.Second,
				Name:      30 * time.Second,
				Idle:      5 * time.Minute,
				Write:     10 * time.Second,
			},
		},
	}
}

func (c Config) withDefaults() Config {
	defaults := DefaultConfig()
	if c.MaxConnections == 0 {
		c.MaxConnections = defaults.MaxConnections
	}
	if c.Connection.MaxLineBytes == 0 {
		c.Connection.MaxLineBytes = defaults.Connection.MaxLineBytes
	}
	t := &c.Connection.Timeouts
	durations := defaults.Connection.Timeouts
	if t.Handshake == 0 {
		t.Handshake = durations.Handshake
	}
	if t.Name == 0 {
		t.Name = durations.Name
	}
	if t.Idle == 0 {
		t.Idle = durations.Idle
	}
	if t.Write == 0 {
		t.Write = durations.Write
	}
	return c
}

// Validate checks the settings without accessing files or opening sockets.
func (c Config) Validate() error {
	if c.Port > 65535 {
		return errors.New("порт должен быть в диапазоне от 0 до 65535")
	}

	if c.MaxConnections < 0 {
		return errors.New("лимит подключений не может быть отрицательным")
	}
	if c.Connection.MaxLineBytes < 0 {
		return errors.New("лимит размера строки не может быть отрицательным")
	}

	t := c.Connection.Timeouts
	if t.Handshake < 0 || t.Name < 0 || t.Idle < 0 || t.Write < 0 {
		return errors.New("таймауты не могут быть отрицательными")
	}

	if c.NoTLS {
		if c.CertFile != "" || c.KeyFile != "" {
			return errors.New("в режиме без TLS нельзя указывать сертификат и ключ")
		}
		return nil
	}

	if c.CertFile == "" || c.KeyFile == "" {
		return errors.New("для TLS необходимо указать сертификат и ключ")
	}
	return nil
}

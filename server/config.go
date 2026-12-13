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

// Config defines the chat server settings.
type Config struct {
	Port     uint
	CertFile string
	KeyFile  string
	NoTLS    bool
	Timeouts Timeouts
}

// DefaultConfig returns the server defaults. TLS requires a certificate and key.
func DefaultConfig() Config {
	return Config{
		Port: 8000,
		Timeouts: Timeouts{
			Handshake: 10 * time.Second,
			Name:      30 * time.Second,
			Idle:      5 * time.Minute,
			Write:     10 * time.Second,
		},
	}
}

func (t Timeouts) withDefaults() Timeouts {
	defaults := DefaultConfig().Timeouts
	if t.Handshake == 0 {
		t.Handshake = defaults.Handshake
	}
	if t.Name == 0 {
		t.Name = defaults.Name
	}
	if t.Idle == 0 {
		t.Idle = defaults.Idle
	}
	if t.Write == 0 {
		t.Write = defaults.Write
	}
	return t
}

// Validate checks the settings without accessing files or opening sockets.
func (c Config) Validate() error {
	if c.Port > 65535 {
		return errors.New("порт должен быть в диапазоне от 0 до 65535")
	}

	t := c.Timeouts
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

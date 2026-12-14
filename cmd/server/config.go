package main

import (
	"andrewka/chat/internal/server"
	"errors"
	"io"
	"log/slog"
)

type appConfig struct {
	Server  server.Config
	Logging loggingConfig
}

type loggingConfig struct {
	Level  slog.Level
	Format string
}

func (cfg loggingConfig) newLogger(out io.Writer) (*slog.Logger, error) {
	opts := &slog.HandlerOptions{Level: cfg.Level}
	switch cfg.Format {
	case "text":
		return slog.New(slog.NewTextHandler(out, opts)), nil
	case "json":
		return slog.New(slog.NewJSONHandler(out, opts)), nil
	default:
		return nil, errors.New("неизвестный формат логов, выберите text или json")
	}
}

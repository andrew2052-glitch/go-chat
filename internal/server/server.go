package server

import (
	"andrewka/chat/internal/id"
	"andrewka/chat/internal/room"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"sync"
)

// Server holds the configuration and logger shared by successive runs. Use New to create it.
type Server struct {
	cfg    Config
	logger *slog.Logger
}

// New requires a non-nil logger and validates cfg without opening a listener.
func New(cfg Config, logger *slog.Logger) (*Server, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	if logger == nil {
		return nil, errors.New("logger is required")
	}
	return &Server{cfg: cfg.withDefaults(), logger: logger}, nil
}

// Run serves until ctx is canceled or the listener fails.
// Each run starts with an empty chat history.
func (s *Server) Run(ctx context.Context) error {
	listener, err := newListener(s.cfg)
	if err != nil {
		return err
	}
	s.logger.Info("Сервер запущен", "address", listener.Addr().String(), "tls", !s.cfg.NoTLS)

	return s.serve(ctx, listener)
}

func (s *Server) serve(parent context.Context, listener net.Listener) error {
	ctx, cancel := context.WithCancel(parent)
	closeListener := context.AfterFunc(ctx, func() { listener.Close() })
	roomID, err := id.NewPersistent()
	if err != nil {
		closeListener()
		cancel()
		listener.Close()
		return err
	}
	chat := room.New(roomID)
	stop := make(chan struct{})
	done := make(chan struct{})
	go func() { defer close(done); chat.Serve(stop) }()
	var handlers sync.WaitGroup
	defer func() {
		closeListener()
		cancel()
		listener.Close()
		handlers.Wait()
		close(stop)
		<-done
	}()
	slots := make(chan struct{}, s.cfg.MaxConnections)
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
				s.handleConn(ctx, conn, chat)
			}()
		default:
			conn.Close()
		}
	}
}

func (s *Server) handleConn(ctx context.Context, conn net.Conn, chat *room.Room) {
	logger := s.logger.With("address", conn.RemoteAddr().String())
	logger.Debug("Клиент подключился")
	defer logger.Debug("Клиент отключился")

	h := newConnHandler(conn, chat, s.cfg.Connection)
	if err := h.serve(ctx); err != nil && ctx.Err() == nil && err != io.EOF {
		logger.Warn("Ошибка соединения", "error", err)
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

package main

import (
	"andrewka/chat/internal/server"
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"syscall"
)

func main() {
	cfg, err := parseConfig(os.Args[1:], os.LookupEnv)
	if err == flag.ErrHelp {
		return
	}
	if err != nil {
		os.Exit(2) // The parser already reported the error.
	}

	logger, err := cfg.Logging.newLogger(os.Stdout)
	if err != nil {
		log.Fatal(err)
	}
	srv, err := server.New(cfg.Server, logger)
	if err != nil {
		log.Fatal(err)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := srv.Run(ctx); err != nil {
		log.Fatal(err)
	}
}

package main

import (
	"andrewka/chat/server"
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

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := server.Run(ctx, cfg); err != nil {
		log.Fatal(err)
	}
}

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
	cfg := server.DefaultConfig()
	flag.UintVar(&cfg.Port, "port", cfg.Port, "Прослушиваемый порт")
	flag.BoolVar(&cfg.NoTLS, "no-tls", cfg.NoTLS, "Запустить без TLS на 127.0.0.1 для локальной разработки")
	flag.StringVar(&cfg.CertFile, "cert-file", cfg.CertFile, "Путь к сертификату TLS")
	flag.StringVar(&cfg.KeyFile, "key-file", cfg.KeyFile, "Путь к закрытому ключу TLS")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := server.Run(ctx, cfg); err != nil {
		log.Fatal(err)
	}
}

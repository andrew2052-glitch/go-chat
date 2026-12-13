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

var port = flag.Uint("port", 8000, "Прослушиваемый порт")
var noTLS = flag.Bool("no-tls", false, "Запустить без TLS на 127.0.0.1 для локальной разработки")
var certFile = flag.String("cert-file", "", "Путь к сертификату TLS")
var keyFile = flag.String("key-file", "", "Путь к закрытому ключу TLS")

func main() {
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := server.Run(ctx, *port, *certFile, *keyFile, *noTLS); err != nil {
		log.Fatal(err)
	}
}

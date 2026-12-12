package main

import (
	"andrewka/chat/server"
	"flag"
)

var port = flag.Uint("port", 8000, "Прослушиваемый порт")
var noTLS = flag.Bool("no-tls", false, "Запустить без TLS на 127.0.0.1 для локальной разработки")
var certFile = flag.String("cert-file", "", "Путь к сертификату TLS")
var keyFile = flag.String("key-file", "", "Путь к закрытому ключу TLS")

func main() {
	flag.Parse()
	server.Run(*port, *certFile, *keyFile, *noTLS)
}

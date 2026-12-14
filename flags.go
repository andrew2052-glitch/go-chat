package main

import (
	"andrewka/chat/server"
	"flag"
	"fmt"
	"strings"
)

func parseConfig(args []string, lookupEnv func(string) (string, bool)) (server.Config, error) {
	cfg := server.DefaultConfig()
	fs := flag.NewFlagSet("chat", flag.ContinueOnError)

	fs.UintVar(&cfg.Port, "port", cfg.Port, "Прослушиваемый порт")
	fs.BoolVar(&cfg.NoTLS, "no-tls", cfg.NoTLS, "Запустить без TLS на 127.0.0.1 для локальной разработки")
	fs.StringVar(&cfg.CertFile, "cert-file", cfg.CertFile, "Путь к сертификату TLS")
	fs.StringVar(&cfg.KeyFile, "key-file", cfg.KeyFile, "Путь к закрытому ключу TLS")
	fs.IntVar(&cfg.MaxConnections, "max-connections", cfg.MaxConnections, "Максимальное число одновременных подключений")
	fs.IntVar(&cfg.Connection.MaxLineBytes, "max-line-bytes", cfg.Connection.MaxLineBytes, "Максимальный размер строки в байтах с учётом разделителя")

	t := &cfg.Connection.Timeouts
	fs.DurationVar(&t.Handshake, "handshake-timeout", t.Handshake, "Время на установку TLS-соединения")
	fs.DurationVar(&t.Name, "name-timeout", t.Name, "Время на ввод имени")
	fs.DurationVar(&t.Idle, "idle-timeout", t.Idle, "Время ожидания следующего сообщения")
	fs.DurationVar(&t.Write, "write-timeout", t.Write, "Время на отправку одного сообщения")

	if err := fs.Parse(args); err != nil {
		return server.Config{}, err
	}
	if err := applyEnv(fs, lookupEnv); err != nil {
		fmt.Fprintln(fs.Output(), err)
		return server.Config{}, err
	}
	return cfg, nil
}

// Explicit flags win, even when the corresponding environment value is invalid.
func applyEnv(fs *flag.FlagSet, lookupEnv func(string) (string, bool)) error {
	explicit := make(map[string]bool)
	fs.Visit(func(f *flag.Flag) { explicit[f.Name] = true })

	var err error
	fs.VisitAll(func(f *flag.Flag) {
		if err != nil || explicit[f.Name] {
			return
		}
		key := "CHAT_" + strings.ToUpper(strings.ReplaceAll(f.Name, "-", "_"))
		if value, ok := lookupEnv(key); ok {
			if e := fs.Set(f.Name, value); e != nil {
				err = fmt.Errorf("некорректное значение %s: %w", key, e)
			}
		}
	})
	return err
}

// Command flick-server is the account and sync backend for Flick (刷词).
//
// It keeps everything in one SQLite file and is meant to sit behind Caddy on
// 127.0.0.1. Run "flick-server backup <file>" for an online backup.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

type config struct {
	Addr           string
	DB             string
	Secret         []byte
	MailFrom       string
	ResendKey      string
	MailDailyLimit int
	DevMail        bool // log codes instead of sending them
	GoogleClients  []string
	ClientIPHeader string
	MaxRecords     int
}

func loadConfig() (config, error) {
	c := config{
		Addr:           env("FLICK_ADDR", "127.0.0.1:8080"),
		DB:             env("FLICK_DB", "flick.db"),
		Secret:         []byte(os.Getenv("FLICK_SECRET")),
		MailFrom:       env("FLICK_MAIL_FROM", "刷词 <login@example.com>"),
		ResendKey:      os.Getenv("RESEND_API_KEY"),
		DevMail:        os.Getenv("FLICK_DEV_MAIL") == "1",
		ClientIPHeader: os.Getenv("FLICK_CLIENT_IP_HEADER"),
	}
	var err error
	if c.MailDailyLimit, err = strconv.Atoi(env("FLICK_MAIL_DAILY_LIMIT", "90")); err != nil {
		return c, fmt.Errorf("FLICK_MAIL_DAILY_LIMIT: %w", err)
	}
	if c.MaxRecords, err = strconv.Atoi(env("FLICK_MAX_RECORDS", "300000")); err != nil {
		return c, fmt.Errorf("FLICK_MAX_RECORDS: %w", err)
	}
	for _, id := range strings.Split(os.Getenv("GOOGLE_CLIENT_IDS"), ",") {
		if id = strings.TrimSpace(id); id != "" {
			c.GoogleClients = append(c.GoogleClients, id)
		}
	}
	if len(c.Secret) < 32 {
		return c, errors.New("FLICK_SECRET must be at least 32 bytes (openssl rand -hex 32)")
	}
	if !c.DevMail && c.ResendKey == "" {
		return c, errors.New("set RESEND_API_KEY, or FLICK_DEV_MAIL=1 to log codes during development")
	}
	return c, nil
}

func env(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))
	if len(os.Args) == 3 && os.Args[1] == "backup" {
		if err := backup(env("FLICK_DB", "flick.db"), os.Args[2]); err != nil {
			slog.Error("backup failed", "err", err)
			os.Exit(1)
		}
		return
	}
	if err := run(); err != nil {
		slog.Error("server stopped", "err", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	db, err := openDB(cfg.DB)
	if err != nil {
		return err
	}
	defer db.Close()

	var mailer mailer = resendMailer{key: cfg.ResendKey, from: cfg.MailFrom, client: &http.Client{Timeout: 10 * time.Second}}
	if cfg.DevMail {
		mailer = logMailer{}
	}
	s := newServer(cfg, db, mailer, newGoogleVerifier(cfg.GoogleClients))

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	go s.janitor(ctx)

	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           s.routes(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    16 << 10,
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	slog.Info("listening", "addr", cfg.Addr, "db", cfg.DB, "google_clients", len(cfg.GoogleClients), "dev_mail", cfg.DevMail)
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return srv.Shutdown(shutdown)
}

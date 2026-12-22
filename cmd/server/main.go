// Command server answers Twilio calls and keeps the credit book.
package main

import (
	"context"
	"crypto/rand"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/YonAndualem/dubeline/internal/api"
	"github.com/YonAndualem/dubeline/internal/ledger"
	"github.com/YonAndualem/dubeline/internal/nlu"
	"github.com/YonAndualem/dubeline/internal/twilio"
)

func main() {
	if err := run(); err != nil {
		slog.Error("stopped", "err", err)
		os.Exit(1)
	}
}

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	dev := os.Getenv("DEV_MODE") == "true"
	h := &twilio.Handler{
		PublicURL: strings.TrimRight(env("PUBLIC_URL", "https://localhost"), "/"),
		AuthToken: os.Getenv("TWILIO_AUTH_TOKEN"),
		Secret:    make([]byte, 32),
		Parser:    nlu.Rules{},
	}
	if _, err := rand.Read(h.Secret); err != nil {
		return err
	}
	if h.AuthToken == "" && !dev {
		return errors.New("TWILIO_AUTH_TOKEN is missing; set DEV_MODE=true to run without Twilio")
	}
	if !strings.HasPrefix(h.PublicURL, "https://") {
		return errors.New("PUBLIC_URL must start with https://")
	}

	if url := os.Getenv("DATABASE_URL"); url != "" {
		pg, err := ledger.OpenPostgres(ctx, url)
		if err != nil {
			return err
		}
		defer pg.Close()
		h.Store = pg
	} else if dev {
		slog.Warn("DATABASE_URL is empty, so entries are lost when the server stops")
		h.Store = ledger.NewMemory()
	} else {
		return errors.New("DATABASE_URL is missing")
	}

	if key := os.Getenv("LLM_API_KEY"); key != "" {
		base, model := os.Getenv("LLM_BASE_URL"), os.Getenv("LLM_MODEL")
		if base == "" || model == "" {
			return errors.New("LLM_API_KEY also needs LLM_BASE_URL and LLM_MODEL")
		}
		h.Parser = nlu.LLM{BaseURL: base, APIKey: key, Model: model, Effort: os.Getenv("LLM_REASONING_EFFORT")}
	} else {
		slog.Warn("LLM_API_KEY is empty, so only the built-in sentence rules are used")
	}

	mux := http.NewServeMux()
	mux.Handle("/", h.Routes())
	if token := os.Getenv("API_TOKEN"); token != "" {
		if len(token) < 16 {
			return errors.New("API_TOKEN must have at least 16 characters")
		}
		mux.Handle("GET /api/book", api.Book(h.Store, token))
	}
	srv := &http.Server{Addr: ":" + env("PORT", "8080"), Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		srv.Shutdown(c)
	}()
	slog.Info("listening", "addr", srv.Addr)
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/emityoffwhite/ws-chat/internal/config"
	"github.com/emityoffwhite/ws-chat/internal/handler"
	"github.com/emityoffwhite/ws-chat/internal/hub"
)

func main() {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	cfg := config.Load()

	h := hub.New(logger)
	go h.Run()

	hd := handler.NewHandler(h, logger, "./web")

	srv := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      hd.Routes(),
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
		// IdleTimeout не задаём намеренно: WebSocket-соединения - долгоживущие,
		// агрессивный idle timeout оборвал бы их без активной переписки.
	}

	go func() {
		logger.Info("starting server", "port", cfg.Port)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			logger.Error("server failed", "error", err)
			os.Exit(1)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, syscall.SIGINT, syscall.SIGTERM)
	<-stop

	logger.Info("shutting down server gracefully")

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		logger.Error("graceful shutdown failed", "error", err)
		os.Exit(1)
	}

	logger.Info("server stopped")
}

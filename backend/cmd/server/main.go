// Command server runs the Call Booking Calendar HTTP API.
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/go-chi/chi/v5"

	"github.com/GrvHldr/ai-for-developers-project-387/backend/internal/config"
	"github.com/GrvHldr/ai-for-developers-project-387/backend/internal/httpapi"
	"github.com/GrvHldr/ai-for-developers-project-387/backend/internal/httpapi/gen"
	"github.com/GrvHldr/ai-for-developers-project-387/backend/internal/store"
	"github.com/GrvHldr/ai-for-developers-project-387/backend/internal/web"
)

func main() {
	if err := run(); err != nil {
		slog.Error("server exited with error", slog.Any("error", err))
		os.Exit(1)
	}
	slog.Info("server stopped")
}

func run() error {
	cfg := config.Load()
	workingHours, err := cfg.WorkingHours()
	if err != nil {
		return fmt.Errorf("invalid configuration: %w", err)
	}
	api := httpapi.NewServer(store.NewMemoryStore(workingHours))

	router := chi.NewRouter()
	router.Route("/api", func(sub chi.Router) {
		gen.HandlerFromMux(api, sub)
	})
	// The catch-all serves the built frontend when WEB_DIR is set;
	// API paths keep priority over it.
	if cfg.WebDir != "" {
		router.Handle("/*", web.Handler(cfg.WebDir))
	}

	srv := &http.Server{
		Addr:              ":" + cfg.Port,
		Handler:           router,
		ReadHeaderTimeout: 5 * time.Second,
	}

	errCh := make(chan error, 1)
	go func() {
		slog.Info("api server listening", slog.String("addr", srv.Addr))
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- fmt.Errorf("api server failed: %w", err)
		}
	}()

	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)

	select {
	case err := <-errCh:
		return err
	case <-stop:
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if err := srv.Shutdown(ctx); err != nil {
			return fmt.Errorf("graceful shutdown failed: %w", err)
		}
		return nil
	}
}

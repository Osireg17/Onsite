package main

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/osiobomighie/onsite/server/internal/logging"
	"github.com/osiobomighie/onsite/server/internal/webserver"
	"go.uber.org/zap"
)

func main() {
	logger, err := logging.Init()
	if err != nil {
		panic(err)
	}
	defer func() { _ = logger.Sync() }()

	apiHost := os.Getenv("API_PRIVATE_DOMAIN")
	if apiHost == "" {
		zap.L().Fatal("API_PRIVATE_DOMAIN is required")
	}
	apiPort := os.Getenv("API_PRIVATE_PORT")
	if apiPort == "" {
		apiPort = "3000" // cmd/api/main.go's own PORT fallback
	}
	apiTarget, err := url.Parse("http://" + apiHost + ":" + apiPort)
	if err != nil {
		zap.L().Fatal("invalid API_PRIVATE_DOMAIN", zap.Error(err))
	}

	adminHost := os.Getenv("ADMIN_PRIVATE_DOMAIN")
	if adminHost == "" {
		zap.L().Fatal("ADMIN_PRIVATE_DOMAIN is required")
	}
	adminPort := os.Getenv("ADMIN_PRIVATE_PORT")
	if adminPort == "" {
		adminPort = "3002" // cmd/admin/config.go's own PORT fallback
	}
	adminTarget, err := url.Parse("http://" + adminHost + ":" + adminPort)
	if err != nil {
		zap.L().Fatal("invalid ADMIN_PRIVATE_DOMAIN", zap.Error(err))
	}

	staticDir := os.Getenv("STATIC_DIR")
	if staticDir == "" {
		staticDir = "web/dist" // relative to the repo root the build runs from
	}

	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	srv := &http.Server{Addr: ":" + port, Handler: webserver.NewHandler(apiTarget, adminTarget, staticDir)}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			zap.L().Fatal("webserver error", zap.Error(err))
		}
	}()

	zap.L().Info("webserver listening", zap.String("port", port), zap.String("api_target", apiTarget.String()), zap.String("admin_target", adminTarget.String()))
	<-ctx.Done()

	zap.L().Info("shutting down webserver")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		zap.L().Error("webserver shutdown error", zap.Error(err))
	}
}

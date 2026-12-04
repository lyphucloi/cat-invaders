package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	openmatchpb "github.com/googleforgames/open-match2/v2/pkg/pb"
	"github.com/grpc-ecosystem/grpc-gateway/v2/runtime"
	sessionv1 "github.com/lyphucloi/cat-invaders/pkg/pb/catinvaders/session/v1"
	"github.com/lyphucloi/cat-invaders/services/game-api/internal/config"
	"github.com/lyphucloi/cat-invaders/services/game-api/internal/handler"
	"github.com/lyphucloi/cat-invaders/services/game-api/internal/openmatch/matchfunction"
	"github.com/lyphucloi/cat-invaders/services/game-api/internal/postgres"
	"github.com/lyphucloi/cat-invaders/services/game-api/internal/session"
	"google.golang.org/grpc"
)

func Run() error {
	// 1. Load configuration.
	configPath := os.Getenv("GAME_API_CONFIG")
	if configPath == "" {
		configPath = "services/game-api/config/config.yaml"
	}

	cfg, err := config.Load(configPath)
	if err != nil {
		return fmt.Errorf("load configuration: %w", err)
	}

	// 2. Initialize logger.
	logger := newLogger(cfg.Logging)
	slog.SetDefault(logger)

	logger.Info(
		"starting application",
		"name", cfg.App.Name,
		"environment", cfg.App.Environment,
	)

	// 3. Application lifecycle context.
	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	// 4. Connect to PostgreSQL.
	dbCtx, cancelDB := context.WithTimeout(ctx, 10*time.Second)
	defer cancelDB()

	db, err := postgres.NewDatabase(dbCtx, postgres.Config{
		URL:             cfg.Database.URL,
		MaxOpenConns:    cfg.Database.MaxOpenConnections,
		MaxIdleConns:    cfg.Database.MaxIdleConnections,
		ConnMaxLifetime: cfg.Database.ConnectionMaxLifetime,
		ConnMaxIdleTime: cfg.Database.ConnectionMaxIdleTime,
	})
	if err != nil {
		return fmt.Errorf("initialize database: %w", err)
	}
	defer db.Close()

	logger.Info("connected to PostgreSQL")

	// 5. Initialize repository.
	sessionRepository := postgres.NewSessionRepository(db)

	// 6. Initialize business service.
	sessionService := session.NewService(sessionRepository)

	// 7. Initialize gRPC handler.
	sessionHandler := handler.NewSessionServer(sessionService)

	// 8. Initialize gRPC server.
	grpcAddress := net.JoinHostPort(
		cfg.Server.Host,
		strconv.Itoa(cfg.Server.Port+1),
	)

	grpcListener, err := net.Listen("tcp", grpcAddress)
	if err != nil {
		return fmt.Errorf("listen gRPC: %w", err)
	}
	defer grpcListener.Close()

	grpcServer := grpc.NewServer()

	sessionv1.RegisterSessionServiceServer(
		grpcServer,
		sessionHandler,
	)

	mmfServer := matchfunction.NewServer()

	openmatchpb.RegisterMatchMakingFunctionServiceServer(
		grpcServer,
		mmfServer,
	)

	// 9. Initialize REST gateway.
	// The generated gateway forwards REST requests directly to
	// the same gRPC handler implementation.
	gatewayMux := runtime.NewServeMux()

	if err := sessionv1.RegisterSessionServiceHandlerServer(
		ctx,
		gatewayMux,
		sessionHandler,
	); err != nil {
		return fmt.Errorf("register HTTP gateway: %w", err)
	}

	// 10. Register health endpoints on the same gateway mux.
	if err := gatewayMux.HandlePath(
		"GET",
		"/healthz",
		func(
			w http.ResponseWriter,
			r *http.Request,
			pathParams map[string]string,
		) {
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
		},
	); err != nil {
		return fmt.Errorf("register health endpoint: %w", err)
	}

	if err := gatewayMux.HandlePath(
		"GET",
		"/readyz",
		func(
			w http.ResponseWriter,
			r *http.Request,
			pathParams map[string]string,
		) {
			readyCtx, cancel := context.WithTimeout(
				r.Context(),
				2*time.Second,
			)
			defer cancel()

			if err := db.PingContext(readyCtx); err != nil {
				http.Error(
					w,
					"database unavailable",
					http.StatusServiceUnavailable,
				)
				return
			}

			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ready"))
		},
	); err != nil {
		return fmt.Errorf("register readiness endpoint: %w", err)
	}

	httpAddress := net.JoinHostPort(
		cfg.Server.Host,
		strconv.Itoa(cfg.Server.Port),
	)

	httpServer := &http.Server{
		Addr:              httpAddress,
		Handler:           gatewayMux,
		ReadHeaderTimeout: cfg.Server.ReadTimeout,
		WriteTimeout:      cfg.Server.WriteTimeout,
		IdleTimeout:       cfg.Server.IdleTimeout,
	}

	// 11. Start both servers.
	serverErrors := make(chan error, 2)

	go func() {
		logger.Info("HTTP server listening", "address", httpAddress)

		if err := httpServer.ListenAndServe(); err != nil &&
			!errors.Is(err, http.ErrServerClosed) {
			serverErrors <- fmt.Errorf("HTTP server: %w", err)
		}
	}()

	go func() {
		logger.Info("gRPC server listening", "address", grpcAddress)

		if err := grpcServer.Serve(grpcListener); err != nil {
			serverErrors <- fmt.Errorf("gRPC server: %w", err)
		}
	}()

	// 12. Wait for shutdown signal or server failure.
	var runErr error

	select {
	case err := <-serverErrors:
		runErr = err
		logger.Error("server failed", "error", err)

	case <-ctx.Done():
		logger.Info("shutdown signal received")
	}

	// 13. Gracefully shut down both servers.
	shutdownCtx, cancelShutdown := context.WithTimeout(
		context.Background(),
		cfg.Server.ShutdownTimeout,
	)
	defer cancelShutdown()

	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		logger.Error("HTTP graceful shutdown failed", "error", err)
		_ = httpServer.Close()
	}

	grpcStopped := make(chan struct{})

	go func() {
		grpcServer.GracefulStop()
		close(grpcStopped)
	}()

	select {
	case <-grpcStopped:
		logger.Info("gRPC server stopped gracefully")

	case <-shutdownCtx.Done():
		logger.Warn("gRPC graceful shutdown timed out")
		grpcServer.Stop()
	}

	logger.Info("application stopped successfully")

	return runErr
}

func newLogger(cfg config.LoggingConfig) *slog.Logger {
	level := slog.LevelInfo

	switch cfg.Level {
	case "debug":
		level = slog.LevelDebug
	case "info":
		level = slog.LevelInfo
	case "warn":
		level = slog.LevelWarn
	case "error":
		level = slog.LevelError
	}

	options := &slog.HandlerOptions{
		Level: level,
	}

	if cfg.Format == "json" {
		return slog.New(slog.NewJSONHandler(os.Stdout, options))
	}

	return slog.New(slog.NewTextHandler(os.Stdout, options))
}

package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"presence-service/config"
	"presence-service/internal/metrics"
	"presence-service/internal/repository/redis"
	"presence-service/internal/service"
	"presence-service/internal/websocket"

	"github.com/prometheus/client_golang/prometheus/promhttp"
	"github.com/sirupsen/logrus"
)

func main() {
	// Initialize logger
	logger := logrus.New()
	logger.SetFormatter(&logrus.JSONFormatter{})
	logger.SetOutput(os.Stdout)

	// Load configuration
	cfg, err := config.Load()
	if err != nil {
		logger.WithError(err).Fatal("Failed to load configuration")
	}

	// Set log level
	level, err := logrus.ParseLevel(cfg.Logging.Level)
	if err != nil {
		level = logrus.InfoLevel
	}
	logger.SetLevel(level)

	logger.Info("Starting Presence Service...")

	// Initialize Redis repository
	redisRepo, err := redis.NewRedisRepository(&cfg.Redis)
	if err != nil {
		logger.WithError(err).Fatal("Failed to initialize Redis repository")
	}
	defer redisRepo.Close()

	// Initialize Redis pub/sub
	redisPubSub, err := redis.NewRedisPubSub(&cfg.Redis, logger)
	if err != nil {
		logger.WithError(err).Fatal("Failed to initialize Redis pub/sub")
	}
	defer redisPubSub.Close()

	// Initialize presence service
	presenceService := service.NewPresenceService(
		redisRepo,
		redisPubSub,
		&cfg.Presence,
		logger,
	)

	// Initialize WebSocket hub
	hub := websocket.NewHub(
		presenceService,
		redisPubSub,
		&cfg.Presence,
		logger,
	)

	// Start hub
	go hub.Run()

	// Initialize WebSocket handler
	wsHandler := websocket.NewHandler(hub, presenceService, logger)

	// Setup HTTP routes
	mux := http.NewServeMux()

	// WebSocket endpoint
	mux.HandleFunc("/ws", wsHandler.ServeWS)

	// Health check endpoint
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte("OK"))
	})

	// Stats endpoint
	mux.HandleFunc("/stats", func(w http.ResponseWriter, r *http.Request) {
		stats := map[string]interface{}{
			"connected_clients": hub.GetClientCount(),
			"connected_users":   len(hub.GetConnectedUsers()),
		}
		w.Header().Set("Content-Type", "application/json")
		fmt.Fprintf(w, `{"connected_clients":%d,"connected_users":%d}`,
			stats["connected_clients"], stats["connected_users"])
	})

	// Create HTTP server
	server := &http.Server{
		Addr:         cfg.ServerAddress(),
		Handler:      mux,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
	}

	// Start metrics server if enabled
	if cfg.Metrics.Enabled {
		go func() {
			metricsMux := http.NewServeMux()
			metricsMux.Handle("/metrics", promhttp.Handler())

			metricsServer := &http.Server{
				Addr:    cfg.MetricsAddress(),
				Handler: metricsMux,
			}

			logger.WithField("address", cfg.MetricsAddress()).Info("Starting metrics server")
			if err := metricsServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
				logger.WithError(err).Error("Metrics server failed")
			}
		}()
	}

	// Start server in goroutine
	go func() {
		logger.WithField("address", cfg.ServerAddress()).Info("Starting HTTP server")
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.WithError(err).Fatal("Server failed")
		}
	}()

	// Update metrics periodically
	go func() {
		ticker := time.NewTicker(10 * time.Second)
		defer ticker.Stop()

		for range ticker.C {
			metrics.ConnectedClients.Set(float64(hub.GetClientCount()))
			metrics.OnlineUsers.Set(float64(len(hub.GetConnectedUsers())))
		}
	}()

	// Wait for interrupt signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logger.Info("Shutting down server...")

	// Graceful shutdown
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Shutdown hub
	hub.Shutdown()

	// Shutdown HTTP server
	if err := server.Shutdown(ctx); err != nil {
		logger.WithError(err).Error("Server forced to shutdown")
	}

	logger.Info("Server exited")
}

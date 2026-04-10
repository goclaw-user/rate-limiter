package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/company/rate-limiter/pkg/api"
	"github.com/company/rate-limiter/pkg/config"
	"github.com/company/rate-limiter/pkg/limiter"
	"github.com/company/rate-limiter/pkg/middleware"
	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

const version = "1.0.0"

func main() {
	// Load configuration
	cfg, err := config.Load("configs/config.yaml")
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to load config: %v\n", err)
		os.Exit(1)
	}

	// Create logger
	logger, err := cfg.NewLogger()
	if err != nil {
		fmt.Fprintf(os.Stderr, "Failed to create logger: %v\n", err)
		os.Exit(1)
	}
	defer logger.Sync()

	logger.Info("Starting rate limiter service",
		zap.String("version", version),
	)

	// Initialize Redis client
	redisClient, err := cfg.NewRedisClient(logger)
	if err != nil {
		logger.Fatal("Failed to initialize Redis client", zap.Error(err))
	}
	defer redisClient.Close()

	// Create rate limiter
	limiterConfig := &limiter.Config{
		DefaultAlgorithm:  limiter.AlgorithmType(cfg.Limiter.DefaultAlgorithm),
		DefaultCapacity:   cfg.Limiter.DefaultCapacity,
		DefaultRate:       cfg.Limiter.DefaultRate,
		DefaultWindow:     cfg.Limiter.DefaultWindow,
		FallbackToMemory:  cfg.Limiter.FallbackToMemory,
		FallbackTTL:       cfg.Limiter.FallbackTTL,
		CheckTimeout:      cfg.Limiter.CheckTimeout,
	}

	rateLimiter, err := limiter.New(redisClient, logger, limiterConfig)
	if err != nil {
		logger.Fatal("Failed to create rate limiter", zap.Error(err))
	}
	defer rateLimiter.Close()

	// Create Gin router
	if cfg.Logging.Format == "console" {
		gin.SetMode(gin.DebugMode)
	} else {
		gin.SetMode(gin.ReleaseMode)
	}

	router := gin.New()

	// Add middleware
	router.Use(gin.Recovery())
	router.Use(loggingMiddleware(logger))
	router.Use(corsMiddleware())

	// Create rate limiting middleware
	rateLimitMiddleware := middleware.New(rateLimiter, &middleware.Config{
		DefaultPolicyID: "default",
		Logger:         logger,
		TrustProxy:     true,
		ExcludePaths:   []string{cfg.Health.Path, cfg.Metrics.Path},
	})

	// Create API handler
	apiHandler := api.NewHandler(rateLimiter, logger)

	// Register API routes
	apiHandler.RegisterRoutes(router)

	// Add example protected routes with rate limiting
	router.GET("/api/protected", rateLimitMiddleware.Handler(), func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"message": "This is a protected endpoint with rate limiting",
			"timestamp": time.Now().Unix(),
		})
	})

	// Start server
	srv := &http.Server{
		Addr:         fmt.Sprintf("%s:%d", cfg.Server.Host, cfg.Server.Port),
		Handler:      router,
		ReadTimeout:  cfg.Server.ReadTimeout,
		WriteTimeout: cfg.Server.WriteTimeout,
	}

	// Graceful shutdown
	go func() {
		logger.Info("Starting HTTP server",
			zap.String("addr", srv.Addr),
			zap.Duration("read_timeout", cfg.Server.ReadTimeout),
			zap.Duration("write_timeout", cfg.Server.WriteTimeout),
		)

		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Fatal("Server failed to start", zap.Error(err))
		}
	}()

	// Wait for interrupt signal
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logger.Info("Shutting down server...")

	// Graceful shutdown with timeout
	ctx, cancel := context.WithTimeout(context.Background(), cfg.Server.ShutdownTimeout)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		logger.Error("Server forced to shutdown", zap.Error(err))
	}

	logger.Info("Server exited")
}

// loggingMiddleware creates a logging middleware
func loggingMiddleware(logger *zap.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		query := c.Request.URL.RawQuery

		c.Next()

		latency := time.Since(start)
		status := c.Writer.Status()

		logger.Info("HTTP request",
			zap.String("method", c.Request.Method),
			zap.String("path", path),
			zap.String("query", query),
			zap.Int("status", status),
			zap.Duration("latency", latency),
			zap.String("ip", c.ClientIP()),
			zap.String("user_agent", c.Request.UserAgent()),
		)
	}
}

// corsMiddleware creates a CORS middleware
func corsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Origin, Content-Type, X-API-Key, Authorization")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}

		c.Next()
	}
}

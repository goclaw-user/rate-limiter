package config

import (
	"context"
	"fmt"
	"os"
	"time"

	"github.com/redis/go-redis/v9"
	"gopkg.in/yaml.v3"
	"go.uber.org/zap"
)

// Config represents the application configuration
type Config struct {
	Server    ServerConfig    `yaml:"server"`
	Redis     RedisConfig     `yaml:"redis"`
	Limiter   LimiterConfig   `yaml:"limiter"`
	Metrics   MetricsConfig   `yaml:"metrics"`
	Logging   LoggingConfig   `yaml:"logging"`
	Health    HealthConfig    `yaml:"health"`
	Admin     AdminConfig     `yaml:"admin"`
}

// ServerConfig represents server configuration
type ServerConfig struct {
	Host            string        `yaml:"host"`
	Port            int           `yaml:"port"`
	ReadTimeout     time.Duration `yaml:"read_timeout"`
	WriteTimeout    time.Duration `yaml:"write_timeout"`
	ShutdownTimeout time.Duration `yaml:"shutdown_timeout"`
}

// RedisConfig represents Redis configuration
type RedisConfig struct {
	Cluster         bool                 `yaml:"cluster"`
	Addrs           []string             `yaml:"addrs"`
	Password        string               `yaml:"password"`
	DB              int                  `yaml:"db"`
	PoolSize        int                  `yaml:"pool_size"`
	MinIdleConns    int                  `yaml:"min_idle_conns"`
	MaxRetries      int                  `yaml:"max_retries"`
	ReadTimeout     time.Duration        `yaml:"read_timeout"`
	WriteTimeout    time.Duration        `yaml:"write_timeout"`
	PoolTimeout     time.Duration        `yaml:"pool_timeout"`
	DialTimeout     time.Duration        `yaml:"dial_timeout"`
	CircuitBreaker  CircuitBreakerConfig `yaml:"circuit_breaker"`
}

// CircuitBreakerConfig represents circuit breaker configuration
type CircuitBreakerConfig struct {
	Enabled      bool          `yaml:"enabled"`
	MaxRequests  uint32        `yaml:"max_requests"`
	Interval     time.Duration `yaml:"interval"`
	Timeout      time.Duration `yaml:"timeout"`
	ReadyToTrip  uint32        `yaml:"ready_to_trip"`
}

// LimiterConfig represents rate limiter configuration
type LimiterConfig struct {
	DefaultAlgorithm string        `yaml:"default_algorithm"`
	DefaultCapacity  int           `yaml:"default_capacity"`
	DefaultRate      float64       `yaml:"default_rate"`
	DefaultWindow    int           `yaml:"default_window"`
	FallbackToMemory bool          `yaml:"fallback_to_memory"`
	FallbackTTL      time.Duration `yaml:"fallback_ttl"`
	CheckTimeout     time.Duration `yaml:"check_timeout"`
}

// MetricsConfig represents metrics configuration
type MetricsConfig struct {
	Enabled            bool          `yaml:"enabled"`
	Path               string        `yaml:"path"`
	HistogramBuckets   []float64     `yaml:"histogram_buckets"`
}

// LoggingConfig represents logging configuration
type LoggingConfig struct {
	Level          string   `yaml:"level"`
	Format         string   `yaml:"format"`
	Encoding       string   `yaml:"encoding"`
	OutputPaths    []string `yaml:"output_paths"`
	ErrorOutputPaths []string `yaml:"error_output_paths"`
}

// HealthConfig represents health check configuration
type HealthConfig struct {
	Enabled        bool          `yaml:"enabled"`
	Path           string        `yaml:"path"`
	CheckInterval  time.Duration `yaml:"check_interval"`
	Timeout        time.Duration `yaml:"timeout"`
}

// AdminConfig represents admin API configuration
type AdminConfig struct {
	Enabled       bool     `yaml:"enabled"`
	APIKeyHeader  string   `yaml:"api_key_header"`
	APIKeys       []string `yaml:"api_keys"`
}

// Load loads configuration from file
func Load(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("failed to read config file: %w", err)
	}

	var cfg Config
	if err := yaml.Unmarshal(data, &cfg); err != nil {
		return nil, fmt.Errorf("failed to parse config: %w", err)
	}

	// Apply environment variable overrides
	if err := cfg.applyEnvOverrides(); err != nil {
		return nil, fmt.Errorf("failed to apply env overrides: %w", err)
	}

	// Set defaults
	cfg.setDefaults()

	// Validate configuration
	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("invalid configuration: %w", err)
	}

	return &cfg, nil
}

// applyEnvOverrides applies environment variable overrides
func (c *Config) applyEnvOverrides() error {
	if host := os.Getenv("SERVER_HOST"); host != "" {
		c.Server.Host = host
	}
	if port := os.Getenv("SERVER_PORT"); port != "" {
		if _, err := fmt.Sscanf(port, "%d", &c.Server.Port); err != nil {
			return fmt.Errorf("invalid SERVER_PORT: %w", err)
		}
	}

	if addrs := os.Getenv("REDIS_ADDRS"); addrs != "" {
		c.Redis.Addrs = []string{addrs}
	}
	if password := os.Getenv("REDIS_PASSWORD"); password != "" {
		c.Redis.Password = password
	}
	if db := os.Getenv("REDIS_DB"); db != "" {
		if _, err := fmt.Sscanf(db, "%d", &c.Redis.DB); err != nil {
			return fmt.Errorf("invalid REDIS_DB: %w", err)
		}
	}

	if level := os.Getenv("LOG_LEVEL"); level != "" {
		c.Logging.Level = level
	}

	return nil
}

// setDefaults sets default values for configuration
func (c *Config) setDefaults() {
	if c.Server.Host == "" {
		c.Server.Host = "0.0.0.0"
	}
	if c.Server.Port == 0 {
		c.Server.Port = 8080
	}
	if c.Server.ReadTimeout == 0 {
		c.Server.ReadTimeout = 30 * time.Second
	}
	if c.Server.WriteTimeout == 0 {
		c.Server.WriteTimeout = 30 * time.Second
	}
	if c.Server.ShutdownTimeout == 0 {
		c.Server.ShutdownTimeout = 30 * time.Second
	}

	if len(c.Redis.Addrs) == 0 {
		c.Redis.Addrs = []string{"localhost:6379"}
	}
	if c.Redis.PoolSize == 0 {
		c.Redis.PoolSize = 50
	}
	if c.Redis.MinIdleConns == 0 {
		c.Redis.MinIdleConns = 10
	}
	if c.Redis.MaxRetries == 0 {
		c.Redis.MaxRetries = 3
	}
	if c.Redis.ReadTimeout == 0 {
		c.Redis.ReadTimeout = 2 * time.Second
	}
	if c.Redis.WriteTimeout == 0 {
		c.Redis.WriteTimeout = 2 * time.Second
	}
	if c.Redis.PoolTimeout == 0 {
		c.Redis.PoolTimeout = 5 * time.Second
	}
	if c.Redis.DialTimeout == 0 {
		c.Redis.DialTimeout = 5 * time.Second
	}

	if c.Limiter.DefaultAlgorithm == "" {
		c.Limiter.DefaultAlgorithm = "token_bucket"
	}
	if c.Limiter.DefaultCapacity == 0 {
		c.Limiter.DefaultCapacity = 100
	}
	if c.Limiter.DefaultRate == 0 {
		c.Limiter.DefaultRate = 10.0
	}
	if c.Limiter.DefaultWindow == 0 {
		c.Limiter.DefaultWindow = 60
	}
	if c.Limiter.FallbackTTL == 0 {
		c.Limiter.FallbackTTL = 5 * time.Minute
	}
	if c.Limiter.CheckTimeout == 0 {
		c.Limiter.CheckTimeout = 200 * time.Millisecond
	}

	if len(c.Metrics.HistogramBuckets) == 0 {
		c.Metrics.HistogramBuckets = []float64{
			0.001, 0.005, 0.010, 0.025, 0.050,
			0.100, 0.250, 0.500, 1.000, 2.500,
			5.000, 10.000,
		}
	}

	if c.Logging.Level == "" {
		c.Logging.Level = "info"
	}
	if c.Logging.Format == "" {
		c.Logging.Format = "json"
	}
	if c.Logging.Encoding == "" {
		c.Logging.Encoding = "json"
	}
	if len(c.Logging.OutputPaths) == 0 {
		c.Logging.OutputPaths = []string{"stdout"}
	}
	if len(c.Logging.ErrorOutputPaths) == 0 {
		c.Logging.ErrorOutputPaths = []string{"stderr"}
	}

	if c.Health.Path == "" {
		c.Health.Path = "/health"
	}
	if c.Health.CheckInterval == 0 {
		c.Health.CheckInterval = 30 * time.Second
	}
	if c.Health.Timeout == 0 {
		c.Health.Timeout = 10 * time.Second
	}

	if c.Admin.APIKeyHeader == "" {
		c.Admin.APIKeyHeader = "X-API-Key"
	}
}

// validate validates the configuration
func (c *Config) validate() error {
	if c.Server.Port < 1 || c.Server.Port > 65535 {
		return fmt.Errorf("invalid server port: %d", c.Server.Port)
	}

	if len(c.Redis.Addrs) == 0 {
		return fmt.Errorf("redis addresses are required")
	}

	if c.Redis.PoolSize < 1 {
		return fmt.Errorf("redis pool size must be at least 1")
	}

	if c.Limiter.DefaultCapacity < 1 {
		return fmt.Errorf("default capacity must be at least 1")
	}

	if c.Limiter.DefaultRate <= 0 {
		return fmt.Errorf("default rate must be positive")
	}

	return nil
}

// NewRedisClient creates a new Redis client from configuration
func (c *Config) NewRedisClient(logger *zap.Logger) (*redis.Client, error) {
	client := redis.NewClient(&redis.Options{
		Addr:         c.Redis.Addrs[0],
		Password:     c.Redis.Password,
		DB:           c.Redis.DB,
		PoolSize:     c.Redis.PoolSize,
		MinIdleConns: c.Redis.MinIdleConns,
		MaxRetries:   c.Redis.MaxRetries,
		ReadTimeout:  c.Redis.ReadTimeout,
		WriteTimeout: c.Redis.WriteTimeout,
		PoolTimeout:  c.Redis.PoolTimeout,
		DialTimeout:  c.Redis.DialTimeout,
	})

	// Test connection
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := client.Ping(ctx).Err(); err != nil {
		return nil, fmt.Errorf("failed to connect to Redis: %w", err)
	}

	logger.Info("Connected to Redis",
		zap.String("addr", c.Redis.Addrs[0]),
		zap.Int("db", c.Redis.DB),
	)

	return client, nil
}

// NewLogger creates a new logger from configuration
func (c *Config) NewLogger() (*zap.Logger, error) {
	// Parse log level
	level := zap.InfoLevel
	if err := level.UnmarshalText([]byte(c.Logging.Level)); err != nil {
		return nil, fmt.Errorf("invalid log level: %w", err)
	}

	// Create logger config
	loggerConfig := zap.Config{
		Level:            zap.NewAtomicLevelAt(level),
		Encoding:        c.Logging.Encoding,
		OutputPaths:      c.Logging.OutputPaths,
		ErrorOutputPaths: c.Logging.ErrorOutputPaths,
		EncoderConfig:    zap.NewProductionEncoderConfig(),
	}

	// Adjust encoder config based on format
	if c.Logging.Format == "console" {
		loggerConfig.EncoderConfig = zap.NewDevelopmentEncoderConfig()
	}

	return loggerConfig.Build()
}

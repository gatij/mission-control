package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

// Config holds all configuration for the application
type Config struct {
	// Server configuration
	Server ServerConfig `json:"server"`

	// Queue configuration
	Queue QueueConfig `json:"queue"`

	// Redis configuration
	Redis RedisConfig `json:"redis"`

	// Authentication configuration
	Auth AuthConfig `json:"auth"`

	// Logging configuration
	Log LogConfig `json:"log"`

	// Application configuration
	App AppConfig `json:"app"`
}

// ServerConfig holds HTTP server settings
type ServerConfig struct {
	Host            string        `json:"host"`
	Port            int           `json:"port"`
	ReadTimeout     time.Duration `json:"read_timeout"`
	WriteTimeout    time.Duration `json:"write_timeout"`
	ShutdownTimeout time.Duration `json:"shutdown_timeout"`
}

// QueueConfig holds message queue settings
type QueueConfig struct {
	URL               string        `json:"url"`
	OrdersQueue       string        `json:"orders_queue"`
	StatusQueue       string        `json:"status_queue"`
	AuthQueue         string        `json:"auth_queue"`
	RetryAttempts     int           `json:"retry_attempts"`
	RetryDelay        time.Duration `json:"retry_delay"`
	ConnectionTimeout time.Duration `json:"connection_timeout"`
}

// RedisConfig holds Redis settings
type RedisConfig struct {
	URL      string `json:"url"`
	Password string `json:"password"`
	DB       int    `json:"db"`
}

// AuthConfig holds authentication settings
type AuthConfig struct {
	JWTSecret        string        `json:"jwt_secret"`
	TokenLifetime    time.Duration `json:"token_lifetime"`
	RenewalThreshold time.Duration `json:"renewal_threshold"`
}

// LogConfig holds logging settings
type LogConfig struct {
	Level    string `json:"level"`    // debug, info, warn, error
	Format   string `json:"format"`   // json, console
	Output   string `json:"output"`   // stdout, stderr, file
	Filename string `json:"filename"` // log file path if output=file
}

// AppConfig holds general application settings
type AppConfig struct {
	Environment    string        `json:"environment"`      // dev, test, prod
	ServiceName    string        `json:"service_name"`     // commander, soldier
	WorkerPoolSize int           `json:"worker_pool_size"` // For soldier service
	SyncInterval   time.Duration `json:"sync_interval"`    // Redis sync interval
}

// Load creates configuration from environment variables with sensible defaults
func Load() (*Config, error) {
	cfg := &Config{
		Server: ServerConfig{
			Host:            getEnvOrDefault("SERVER_HOST", "0.0.0.0"),
			Port:            getEnvAsIntOrDefault("SERVER_PORT", 8080),
			ReadTimeout:     getEnvAsDurationOrDefault("SERVER_READ_TIMEOUT", 30*time.Second),
			WriteTimeout:    getEnvAsDurationOrDefault("SERVER_WRITE_TIMEOUT", 30*time.Second),
			ShutdownTimeout: getEnvAsDurationOrDefault("SERVER_SHUTDOWN_TIMEOUT", 10*time.Second),
		},
		Queue: QueueConfig{
			URL:               getEnvOrDefault("RABBITMQ_URL", "amqp://guest:guest@localhost:5672/"),
			OrdersQueue:       getEnvOrDefault("ORDERS_QUEUE", "orders"),
			StatusQueue:       getEnvOrDefault("STATUS_QUEUE", "status"),
			AuthQueue:         getEnvOrDefault("AUTH_QUEUE", "auth"),
			RetryAttempts:     getEnvAsIntOrDefault("QUEUE_RETRY_ATTEMPTS", 3),
			RetryDelay:        getEnvAsDurationOrDefault("QUEUE_RETRY_DELAY", 5*time.Second),
			ConnectionTimeout: getEnvAsDurationOrDefault("QUEUE_CONNECTION_TIMEOUT", 10*time.Second),
		},
		Redis: RedisConfig{
			URL:      getEnvOrDefault("REDIS_URL", "redis://localhost:6379"),
			Password: getEnvOrDefault("REDIS_PASSWORD", ""),
			DB:       getEnvAsIntOrDefault("REDIS_DB", 0),
		},
		Auth: AuthConfig{
			JWTSecret:        getEnvOrDefault("JWT_SECRET", "mission-control-secret-key"),
			TokenLifetime:    getEnvAsDurationOrDefault("TOKEN_LIFETIME", 30*time.Second),
			RenewalThreshold: getEnvAsDurationOrDefault("TOKEN_RENEWAL_THRESHOLD", 5*time.Second),
		},
		Log: LogConfig{
			Level:    getEnvOrDefault("LOG_LEVEL", "info"),
			Format:   getEnvOrDefault("LOG_FORMAT", "json"),
			Output:   getEnvOrDefault("LOG_OUTPUT", "stdout"),
			Filename: getEnvOrDefault("LOG_FILENAME", "app.log"),
		},
		App: AppConfig{
			Environment:    getEnvOrDefault("ENVIRONMENT", "dev"),
			ServiceName:    getEnvOrDefault("SERVICE_NAME", "unknown"),
			WorkerPoolSize: getEnvAsIntOrDefault("WORKER_POOL_SIZE", 10),
			SyncInterval:   getEnvAsDurationOrDefault("SYNC_INTERVAL", 5*time.Second),
		},
	}

	// Validate the configuration
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("invalid configuration: %w", err)
	}

	return cfg, nil
}

// Validate checks if the configuration is valid
func (c *Config) Validate() error {
	// Validate server config
	if c.Server.Port < 1 || c.Server.Port > 65535 {
		return fmt.Errorf("invalid server port: %d", c.Server.Port)
	}

	// Validate auth config
	if c.Auth.JWTSecret == "" {
		return fmt.Errorf("JWT secret cannot be empty")
	}
	if c.Auth.TokenLifetime <= 0 {
		return fmt.Errorf("token lifetime must be positive")
	}

	// Validate log config
	validLogLevels := map[string]bool{"debug": true, "info": true, "warn": true, "error": true}
	if !validLogLevels[c.Log.Level] {
		return fmt.Errorf("invalid log level: %s", c.Log.Level)
	}

	validLogFormats := map[string]bool{"json": true, "console": true}
	if !validLogFormats[c.Log.Format] {
		return fmt.Errorf("invalid log format: %s", c.Log.Format)
	}

	// Validate app config
	validEnvironments := map[string]bool{"dev": true, "test": true, "prod": true}
	if !validEnvironments[c.App.Environment] {
		return fmt.Errorf("invalid environment: %s", c.App.Environment)
	}

	if c.App.WorkerPoolSize < 1 {
		return fmt.Errorf("worker pool size must be at least 1")
	}

	return nil
}

// IsDev returns true if running in development environment
func (c *Config) IsDev() bool {
	return c.App.Environment == "dev"
}

// IsTest returns true if running in test environment
func (c *Config) IsTest() bool {
	return c.App.Environment == "test"
}

// IsProd returns true if running in production environment
func (c *Config) IsProd() bool {
	return c.App.Environment == "prod"
}

// GetServerAddress returns the full server address
func (c *Config) GetServerAddress() string {
	return fmt.Sprintf("%s:%d", c.Server.Host, c.Server.Port)
}

// Helper functions for environment variable parsing

func getEnvOrDefault(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}

func getEnvAsIntOrDefault(key string, defaultValue int) int {
	valueStr := os.Getenv(key)
	if valueStr == "" {
		return defaultValue
	}

	if value, err := strconv.Atoi(valueStr); err == nil {
		return value
	}
	return defaultValue
}

func getEnvAsDurationOrDefault(key string, defaultValue time.Duration) time.Duration {
	valueStr := os.Getenv(key)
	if valueStr == "" {
		return defaultValue
	}

	if value, err := time.ParseDuration(valueStr); err == nil {
		return value
	}
	return defaultValue
}

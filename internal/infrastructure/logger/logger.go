package logger

import (
	"fmt"
	"os"

	"mission-control/internal/config"

	"go.uber.org/zap"
	"go.uber.org/zap/zapcore"
)

// Logger wraps zap.Logger with additional context
type Logger struct {
	*zap.Logger
	config *config.LogConfig
}

// Fields is a type alias for zap.Field for easier usage
type Fields = zap.Field

// New creates a new logger based on the provided configuration
func New(cfg *config.LogConfig) (*Logger, error) {
	// Create encoder config
	encoderConfig := getEncoderConfig(cfg.Format)

	// Create encoder
	var encoder zapcore.Encoder
	if cfg.Format == "json" {
		encoder = zapcore.NewJSONEncoder(encoderConfig)
	} else {
		encoder = zapcore.NewConsoleEncoder(encoderConfig)
	}

	// Create writer syncer
	writeSyncer, err := getWriteSyncer(cfg.Output, cfg.Filename)
	if err != nil {
		return nil, fmt.Errorf("failed to create write syncer: %w", err)
	}

	// Parse log level
	level, err := zapcore.ParseLevel(cfg.Level)
	if err != nil {
		return nil, fmt.Errorf("invalid log level %s: %w", cfg.Level, err)
	}

	// Create core
	core := zapcore.NewCore(encoder, writeSyncer, level)

	// Create logger with options
	zapLogger := zap.New(core,
		zap.AddCaller(),                       // Add file and line info
		zap.AddCallerSkip(1),                  // Skip this wrapper layer
		zap.AddStacktrace(zapcore.ErrorLevel), // Add stack trace for errors
	)

	return &Logger{
		Logger: zapLogger,
		config: cfg,
	}, nil
}

// getEncoderConfig returns encoder configuration based on format
func getEncoderConfig(format string) zapcore.EncoderConfig {
	if format == "json" {
		// Production-friendly JSON format
		config := zap.NewProductionEncoderConfig()
		config.TimeKey = "timestamp"
		config.MessageKey = "message"
		config.LevelKey = "level"
		config.CallerKey = "caller"
		config.StacktraceKey = "stacktrace"
		config.EncodeTime = zapcore.ISO8601TimeEncoder
		config.EncodeLevel = zapcore.LowercaseLevelEncoder
		config.EncodeCaller = zapcore.ShortCallerEncoder
		return config
	} else {
		// Development-friendly console format
		config := zap.NewDevelopmentEncoderConfig()
		config.EncodeLevel = zapcore.CapitalColorLevelEncoder
		config.EncodeTime = zapcore.TimeEncoderOfLayout("15:04:05.000")
		config.EncodeCaller = zapcore.ShortCallerEncoder
		return config
	}
}

// getWriteSyncer creates appropriate write syncer based on output configuration
func getWriteSyncer(output, filename string) (zapcore.WriteSyncer, error) {
	switch output {
	case "stdout":
		return zapcore.AddSync(os.Stdout), nil
	case "stderr":
		return zapcore.AddSync(os.Stderr), nil
	case "file":
		if filename == "" {
			return nil, fmt.Errorf("filename required when output is 'file'")
		}
		file, err := os.OpenFile(filename, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
		if err != nil {
			return nil, fmt.Errorf("failed to open log file %s: %w", filename, err)
		}
		return zapcore.AddSync(file), nil
	default:
		return nil, fmt.Errorf("unsupported output: %s", output)
	}
}

// WithContext creates a logger with additional context fields
func (l *Logger) WithContext(serviceName, version string) *Logger {
	contextLogger := l.Logger.With(
		zap.String("service", serviceName),
		zap.String("version", version),
	)

	return &Logger{
		Logger: contextLogger,
		config: l.config,
	}
}

// WithFields creates a logger with additional fields
func (l *Logger) WithFields(fields ...Fields) *Logger {
	fieldLogger := l.Logger.With(fields...)

	return &Logger{
		Logger: fieldLogger,
		config: l.config,
	}
}

// WithRequestID creates a logger with request ID for tracing
func (l *Logger) WithRequestID(requestID string) *Logger {
	return l.WithFields(zap.String("request_id", requestID))
}

// WithMissionID creates a logger with mission ID for tracing
func (l *Logger) WithMissionID(missionID string) *Logger {
	return l.WithFields(zap.String("mission_id", missionID))
}

// WithSoldierID creates a logger with soldier ID for tracing
func (l *Logger) WithSoldierID(soldierID string) *Logger {
	return l.WithFields(zap.String("soldier_id", soldierID))
}

// LogMissionEvent logs mission-specific events with structured data
func (l *Logger) LogMissionEvent(level zapcore.Level, missionID, event, message string, fields ...Fields) {
	allFields := append([]Fields{
		zap.String("mission_id", missionID),
		zap.String("event_type", event),
	}, fields...)

	l.Logger.Log(level, message, allFields...)
}

// LogAuthEvent logs authentication-related events
func (l *Logger) LogAuthEvent(level zapcore.Level, soldierID, event, message string, fields ...Fields) {
	allFields := append([]Fields{
		zap.String("soldier_id", soldierID),
		zap.String("event_type", event),
	}, fields...)

	l.Logger.Log(level, message, allFields...)
}

// LogQueueEvent logs message queue events
func (l *Logger) LogQueueEvent(level zapcore.Level, queue, event, message string, fields ...Fields) {
	allFields := append([]Fields{
		zap.String("queue_name", queue),
		zap.String("event_type", event),
	}, fields...)

	l.Logger.Log(level, message, allFields...)
}

// Convenience methods for common logging patterns

// InfoWithFields logs info level message with fields
func (l *Logger) InfoWithFields(message string, fields ...Fields) {
	l.Logger.Info(message, fields...)
}

// ErrorWithFields logs error level message with fields
func (l *Logger) ErrorWithFields(message string, fields ...Fields) {
	l.Logger.Error(message, fields...)
}

// WarnWithFields logs warn level message with fields
func (l *Logger) WarnWithFields(message string, fields ...Fields) {
	l.Logger.Warn(message, fields...)
}

// DebugWithFields logs debug level message with fields
func (l *Logger) DebugWithFields(message string, fields ...Fields) {
	l.Logger.Debug(message, fields...)
}

// Sync flushes any buffered log entries
func (l *Logger) Sync() error {
	return l.Logger.Sync()
}

// Global logger instance (will be initialized in main)
var globalLogger *Logger

// SetGlobalLogger sets the global logger instance
func SetGlobalLogger(logger *Logger) {
	globalLogger = logger
}

// GetGlobalLogger returns the global logger instance
func GetGlobalLogger() *Logger {
	if globalLogger == nil {
		// Fallback to a basic logger if not initialized
		cfg := &config.LogConfig{
			Level:  "info",
			Format: "console",
			Output: "stdout",
		}
		logger, _ := New(cfg)
		return logger
	}
	return globalLogger
}

// Package-level convenience functions that use the global logger

// Info logs info level message
func Info(message string, fields ...Fields) {
	GetGlobalLogger().Logger.Info(message, fields...)
}

// Error logs error level message
func Error(message string, fields ...Fields) {
	GetGlobalLogger().Logger.Error(message, fields...)
}

// Warn logs warn level message
func Warn(message string, fields ...Fields) {
	GetGlobalLogger().Logger.Warn(message, fields...)
}

// Debug logs debug level message
func Debug(message string, fields ...Fields) {
	GetGlobalLogger().Logger.Debug(message, fields...)
}

// Helper functions for creating common field types

// String creates a string field
func String(key, value string) Fields {
	return zap.String(key, value)
}

// Int creates an int field
func Int(key string, value int) Fields {
	return zap.Int(key, value)
}

// Bool creates a boolean field
func Bool(key string, value bool) Fields {
	return zap.Bool(key, value)
}

// Duration creates a duration field
func Duration(key string, value interface{}) Fields {
	if d, ok := value.(interface{ String() string }); ok {
		return zap.String(key, d.String())
	}
	return zap.Any(key, value)
}

// Error creates an error field
func Err(err error) Fields {
	return zap.Error(err)
}

// Any creates a field for any value type
func Any(key string, value interface{}) Fields {
	return zap.Any(key, value)
}

// Time creates a time field
func Time(key string, value interface{}) Fields {
	if t, ok := value.(interface{ Format(string) string }); ok {
		return zap.String(key, t.Format("2006-01-02T15:04:05Z07:00"))
	}
	return zap.Any(key, value)
}

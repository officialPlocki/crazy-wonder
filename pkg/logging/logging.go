// Package logging provides centralized logging functionality for the application.
package logging

import (
	"fmt"
	"io"
	"log"
	"os"
	"strings"
	"sync"
	"time"
)

// LogLevel represents the severity level of a log message.
type LogLevel int

const (
	// DEBUG level for detailed debugging information
	DEBUG LogLevel = iota
	// INFO level for general informational messages
	INFO
	// WARN level for warning messages
	WARN
	// ERROR level for error messages
	ERROR
)

// String returns the string representation of a LogLevel.
func (l LogLevel) String() string {
	switch l {
	case DEBUG:
		return "DEBUG"
	case INFO:
		return "INFO"
	case WARN:
		return "WARN"
	case ERROR:
		return "ERROR"
	default:
		return "UNKNOWN"
	}
}

// ParseLogLevel converts a string to a LogLevel.
func ParseLogLevel(s string) LogLevel {
	switch strings.ToUpper(s) {
	case "DEBUG":
		return DEBUG
	case "INFO":
		return INFO
	case "WARN":
		return WARN
	case "ERROR":
		return ERROR
	default:
		return INFO
	}
}

// Logger provides structured logging with levels and component identification.
type Logger struct {
	mu        sync.Mutex
	level     LogLevel
	output    io.Writer
	component string
	logger    *log.Logger
}

var (
	// Global logger instance
	globalLogger *Logger
	loggerMu     sync.RWMutex
)

// Init initializes the global logger with the specified level and component.
func Init(level LogLevel, component string) {
	loggerMu.Lock()
	defer loggerMu.Unlock()

	globalLogger = &Logger{
		level:     level,
		output:    os.Stdout,
		component: component,
		logger:    log.New(os.Stdout, "", 0),
	}
}

// SetLevel sets the log level for the global logger.
func SetLevel(level LogLevel) {
	loggerMu.Lock()
	defer loggerMu.Unlock()

	if globalLogger != nil {
		globalLogger.level = level
	}
}

// New creates a new Logger with the specified component name.
func New(component string) *Logger {
	loggerMu.RLock()
	defer loggerMu.RUnlock()

	if globalLogger == nil {
		// Initialize with default settings
		return &Logger{
			level:     INFO,
			output:    os.Stdout,
			component: component,
			logger:    log.New(os.Stdout, "", 0),
		}
	}

	return &Logger{
		level:     globalLogger.level,
		output:    globalLogger.output,
		component: component,
		logger:    log.New(globalLogger.output, "", 0),
	}
}

// log writes a log message if the level is enabled.
func (l *Logger) log(level LogLevel, format string, args ...interface{}) {
	if level < l.level {
		return
	}

	l.mu.Lock()
	defer l.mu.Unlock()

	timestamp := time.Now().Format("2006-01-02 15:04:05.000")
	msg := fmt.Sprintf(format, args...)
	logLine := fmt.Sprintf("%s [%s] [%s] %s", timestamp, level, l.component, msg)

	l.logger.Println(logLine)
}

// Debug logs a debug message.
func (l *Logger) Debug(format string, args ...interface{}) {
	l.log(DEBUG, format, args...)
}

// Info logs an info message.
func (l *Logger) Info(format string, args ...interface{}) {
	l.log(INFO, format, args...)
}

// Warn logs a warning message.
func (l *Logger) Warn(format string, args ...interface{}) {
	l.log(WARN, format, args...)
}

// Error logs an error message.
func (l *Logger) Error(format string, args ...interface{}) {
	l.log(ERROR, format, args...)
}

// WithField creates a new logger with an additional field in the component name.
func (l *Logger) WithField(key, value string) *Logger {
	return &Logger{
		level:     l.level,
		output:    l.output,
		component: fmt.Sprintf("%s:%s=%s", l.component, key, value),
		logger:    l.logger,
	}
}

// Global convenience functions

// Debug logs a debug message using the global logger.
func Debug(format string, args ...interface{}) {
	loggerMu.RLock()
	defer loggerMu.RUnlock()

	if globalLogger != nil {
		globalLogger.Debug(format, args...)
	}
}

// Info logs an info message using the global logger.
func Info(format string, args ...interface{}) {
	loggerMu.RLock()
	defer loggerMu.RUnlock()

	if globalLogger != nil {
		globalLogger.Info(format, args...)
	}
}

// Warn logs a warning message using the global logger.
func Warn(format string, args ...interface{}) {
	loggerMu.RLock()
	defer loggerMu.RUnlock()

	if globalLogger != nil {
		globalLogger.Warn(format, args...)
	}
}

// Error logs an error message using the global logger.
func Error(format string, args ...interface{}) {
	loggerMu.RLock()
	defer loggerMu.RUnlock()

	if globalLogger != nil {
		globalLogger.Error(format, args...)
	}
}

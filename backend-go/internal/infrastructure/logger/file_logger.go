package logger

import (
	"fmt"
	"log"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// FileLogger provides thread-safe file logging
type FileLogger struct {
	file   *os.File
	logger *log.Logger
	mu     sync.Mutex
}

var (
	defaultLogger *FileLogger
	initOnce      sync.Once
)

// Init initializes the default logger
func Init(logDir string) error {
	var err error
	initOnce.Do(func() {
		defaultLogger, err = NewFileLogger(logDir, "app.log")
	})
	return err
}

// NewFileLogger creates a new file logger
func NewFileLogger(logDir, filename string) (*FileLogger, error) {
	if err := os.MkdirAll(logDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create log directory: %w", err)
	}

	logPath := filepath.Join(logDir, filename)
	file, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return nil, fmt.Errorf("failed to open log file: %w", err)
	}

	return &FileLogger{
		file:   file,
		logger: log.New(file, "", log.LstdFlags|log.Lmicroseconds),
	}, nil
}

// Printf logs a formatted message
func (l *FileLogger) Printf(format string, v ...interface{}) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.logger.Printf(format, v...)
	l.file.Sync() // Flush to disk immediately
}

// Print logs a message
func (l *FileLogger) Print(v ...interface{}) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.logger.Print(v...)
}

// Close closes the log file
func (l *FileLogger) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.file.Close()
}

// Global functions that use the default logger
func Printf(format string, v ...interface{}) {
	if defaultLogger != nil {
		defaultLogger.Printf(format, v...)
	}
}

func Print(v ...interface{}) {
	if defaultLogger != nil {
		defaultLogger.Print(v...)
	}
}

// LogWithTime logs with a custom timestamp format
func LogWithTime(format string, v ...interface{}) {
	if defaultLogger != nil {
		timestamp := time.Now().Format("2006/01/02 15:04:05.000")
		defaultLogger.Printf("[%s] "+format, append([]interface{}{timestamp}, v...)...)
	}
}

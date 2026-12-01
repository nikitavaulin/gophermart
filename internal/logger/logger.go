// Package logger provides the process-wide logger for Gophermart.
package logger

import (
	"fmt"
	"sync"

	"go.uber.org/zap"
)

// Logger wraps the shared Zap logger.
type Logger struct {
	*zap.Logger
}

var get = sync.OnceValues(func() (*Logger, error) {
	log, err := zap.NewProduction()
	if err != nil {
		return nil, fmt.Errorf("initialize Zap logger: %v", err)
	}
	return &Logger{Logger: log}, nil
})

// Get initializes the logger on the first call and returns the shared result.
func Get() (*Logger, error) {
	return get()
}

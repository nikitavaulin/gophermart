package logger_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/nikitavaulin/gophermart/internal/logger"
)

func TestGetReturnsOneLoggerAcrossConcurrentCalls(t *testing.T) {
	const callers = 8
	type result struct {
		instance *logger.Logger
		err      error
	}

	start := make(chan struct{})
	results := make(chan result, callers)
	for range callers {
		go func() {
			<-start
			instance, err := logger.Get()
			results <- result{instance: instance, err: err}
		}()
	}
	close(start)

	first := <-results
	require.NoError(t, first.err)
	require.NotNil(t, first.instance)
	require.NotNil(t, first.instance.Logger)

	for range callers - 1 {
		got := <-results
		require.NoError(t, got.err)
		require.Same(t, first.instance, got.instance)
	}
}

package httpserver

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"go.uber.org/zap"

	"github.com/nikitavaulin/gophermart/internal/logger"
)

const shutdownTimeout = 5 * time.Second

// Server serves the HTTP API.
type Server struct {
	httpServer *http.Server
}

// NewServer creates a server that listens on addr.
func NewServer(addr string) *Server {
	return &Server{httpServer: &http.Server{
		Addr:        addr,
		Handler:     http.NotFoundHandler(),
		ReadTimeout: 10 * time.Second,
	}}
}

// RegisterRouter sets the request handler and applies server-wide middleware. Call it before Run.
func (s *Server) RegisterRouter(router http.Handler, middlewares ...Middleware) {
	s.httpServer.Handler = applyMiddleware(router, middlewares...)
}

// Run serves HTTP and shuts down the server when ctx is canceled.
func (s *Server) Run(ctx context.Context) error {
	if ctx.Err() != nil {
		return nil
	}

	log, err := logger.Get()
	if err != nil {
		return err
	}
	log.Info("starting HTTP server", zap.String("address", s.httpServer.Addr))

	serveErrors := make(chan error, 1)
	go func() {
		serveErrors <- s.httpServer.ListenAndServe()
	}()

	var serveErr, shutdownErr error
	select {
	case serveErr = <-serveErrors:
	case <-ctx.Done():
		log.Info("shutting down HTTP server")
		shutdownCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shutdownTimeout)
		defer cancel()

		if err := s.httpServer.Shutdown(shutdownCtx); err != nil {
			shutdownErr = fmt.Errorf("shut down HTTP server: %w", errors.Join(err, s.httpServer.Close()))
		}
		serveErr = <-serveErrors
	}

	if errors.Is(serveErr, http.ErrServerClosed) {
		serveErr = nil
	} else if serveErr != nil {
		serveErr = fmt.Errorf("run HTTP server: %w", serveErr)
	}
	if err := errors.Join(serveErr, shutdownErr); err != nil {
		return err
	}
	log.Info("HTTP server stopped")
	return nil
}

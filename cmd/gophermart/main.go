// Command gophermart starts the loyalty service.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"
	"time"

	"go.uber.org/zap"

	"github.com/nikitavaulin/gophermart/internal/accrual"
	"github.com/nikitavaulin/gophermart/internal/auth"
	"github.com/nikitavaulin/gophermart/internal/config"
	"github.com/nikitavaulin/gophermart/internal/httpserver"
	"github.com/nikitavaulin/gophermart/internal/logger"
	"github.com/nikitavaulin/gophermart/internal/postgres"
	balancerepository "github.com/nikitavaulin/gophermart/internal/repository/balance"
	orders_repository "github.com/nikitavaulin/gophermart/internal/repository/orders"
	users_repository "github.com/nikitavaulin/gophermart/internal/repository/users"
	accrual_service "github.com/nikitavaulin/gophermart/internal/service/accrual"
	balanceservice "github.com/nikitavaulin/gophermart/internal/service/balance"
	orders_service "github.com/nikitavaulin/gophermart/internal/service/orders"
	users_service "github.com/nikitavaulin/gophermart/internal/service/users"
	balancetransport "github.com/nikitavaulin/gophermart/internal/transport/balance"
	orders_transport_http "github.com/nikitavaulin/gophermart/internal/transport/orders"
	users_transport_http "github.com/nikitavaulin/gophermart/internal/transport/users"
)

const (
	databaseStartupTimeout = 5 * time.Second
	accrualRequestTimeout  = 5 * time.Second
	accrualPollInterval    = 2 * time.Second
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	code := run(ctx, os.Args[1:], os.Stdout, os.Stderr)
	stop()
	os.Exit(code)
}

func run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	cfg, err := config.LoadWithEnvFile(args, ".env", os.LookupEnv)
	if errors.Is(err, flag.ErrHelp) {
		config.PrintUsage(stdout)
		return 0
	}
	if err != nil {
		fmt.Fprintf(stderr, "gophermart: %v\n", err)
		return 2
	}
	jwtManager, err := auth.NewJWTManager(cfg.JWTSecret)
	if err != nil {
		fmt.Fprintf(stderr, "gophermart: %v\n", err)
		return 2
	}

	dbCtx, cancel := context.WithTimeout(ctx, databaseStartupTimeout)
	pool, err := postgres.Open(dbCtx, cfg.DatabaseURI)
	cancel()
	if err != nil {
		fmt.Fprintf(stderr, "gophermart: %v\n", err)
		return 1
	}
	defer pool.Close()

	log, err := logger.Get()
	if err != nil {
		fmt.Fprintf(stderr, "gophermart: %v\n", err)
		return 1
	}
	defer func() { _ = log.Sync() }()

	usersRepository := users_repository.New(pool)
	usersService := users_service.New(usersRepository, jwtManager)
	usersTransport := users_transport_http.New(usersService, cfg.CookieSecure, log.Logger)
	ordersRepository := orders_repository.New(pool)
	ordersService := orders_service.New(ordersRepository)
	ordersTransport := orders_transport_http.New(ordersService, jwtManager, log.Logger)
	balanceRepository := balancerepository.New(pool)
	balanceService := balanceservice.New(balanceRepository)
	balanceTransport := balancetransport.New(balanceService, jwtManager, log.Logger)
	routes := append(usersTransport.Routes(), ordersTransport.Routes()...)
	routes = append(routes, balanceTransport.Routes()...)

	if cfg.AccrualSystemAddress != "" {
		accrualClient := accrual.New(cfg.AccrualSystemAddress, accrualRequestTimeout)
		poller := accrual_service.New(ordersRepository, accrualClient, accrualPollInterval, log.Logger)
		pollCtx, stopPolling := context.WithCancel(ctx)
		pollDone := make(chan struct{})
		go func() {
			defer close(pollDone)
			poller.Run(pollCtx)
		}()
		defer func() {
			stopPolling()
			<-pollDone
		}()
	}

	server := httpserver.NewServer(cfg.RunAddress)
	server.RegisterRouter(
		httpserver.NewRouter(routes...),
		httpserver.LogRequests(log.Logger),
		httpserver.RecoverPanics(log.Logger),
	)
	if err := server.Run(ctx); err != nil {
		log.Error("HTTP server failed", zap.Error(err))
		return 1
	}
	return 0
}

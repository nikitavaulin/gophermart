// Command gophermart starts the loyalty service.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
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
	balancerepo "github.com/nikitavaulin/gophermart/internal/repository/balance"
	ordersrepo "github.com/nikitavaulin/gophermart/internal/repository/orders"
	usersrepo "github.com/nikitavaulin/gophermart/internal/repository/users"
	accrualpoller "github.com/nikitavaulin/gophermart/internal/service/accrual"
	balancesvc "github.com/nikitavaulin/gophermart/internal/service/balance"
	orderssvc "github.com/nikitavaulin/gophermart/internal/service/orders"
	userssvc "github.com/nikitavaulin/gophermart/internal/service/users"
	balancehttp "github.com/nikitavaulin/gophermart/internal/transport/balance"
	ordershttp "github.com/nikitavaulin/gophermart/internal/transport/orders"
	usershttp "github.com/nikitavaulin/gophermart/internal/transport/users"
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
	return runWithListener(ctx, args, stdout, stderr, nil)
}

func runWithListener(ctx context.Context, args []string, stdout, stderr io.Writer, listener net.Listener) int {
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

	usersRepository := usersrepo.New(pool)
	usersService := userssvc.New(usersRepository, jwtManager)
	usersTransport := usershttp.New(usersService, cfg.CookieSecure, log.Logger)

	ordersRepository := ordersrepo.New(pool)
	ordersService := orderssvc.New(ordersRepository)
	ordersTransport := ordershttp.New(ordersService, jwtManager, log.Logger)

	balanceRepository := balancerepo.New(pool)
	balanceService := balancesvc.New(balanceRepository)
	balanceTransport := balancehttp.New(balanceService, jwtManager, log.Logger)

	routes := append(usersTransport.Routes(), ordersTransport.Routes()...)
	routes = append(routes, balanceTransport.Routes()...)

	if cfg.AccrualSystemAddress != "" {
		accrualClient := accrual.New(cfg.AccrualSystemAddress, accrualRequestTimeout, log.Logger)
		poller := accrualpoller.New(ordersRepository, accrualClient, accrualPollInterval, log.Logger)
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
	if listener == nil {
		err = server.Run(ctx)
	} else {
		err = server.Serve(ctx, listener)
	}
	if err != nil {
		log.Error("HTTP server failed", zap.Error(err))
		return 1
	}
	return 0
}

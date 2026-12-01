// Command gophermart starts the loyalty service.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/nikitavaulin/gophermart/internal/config"
	"github.com/nikitavaulin/gophermart/internal/postgres"
)

const databaseStartupTimeout = 5 * time.Second

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	cfg, err := config.Load(args, os.LookupEnv)
	if errors.Is(err, flag.ErrHelp) {
		config.PrintUsage(stdout)
		return 0
	}
	if err != nil {
		fmt.Fprintf(stderr, "gophermart: %v\n", err)
		return 2
	}

	ctx, cancel := context.WithTimeout(context.Background(), databaseStartupTimeout)
	pool, err := postgres.Open(ctx, cfg.DatabaseURI)
	cancel()
	if err != nil {
		fmt.Fprintf(stderr, "gophermart: %v\n", err)
		return 1
	}
	defer pool.Close()

	fmt.Fprintln(stdout, "Hello, Gophermart!")
	return 0
}

// Command gophermart starts the loyalty service.
package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/nikitavaulin/gophermart/internal/config"
)

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	_, err := config.Load(args, os.LookupEnv)
	if errors.Is(err, flag.ErrHelp) {
		config.PrintUsage(stdout)
		return 0
	}
	if err != nil {
		fmt.Fprintf(stderr, "gophermart: %v\n", err)
		return 2
	}

	fmt.Fprintln(stdout, "Hello, Gophermart!")
	return 0
}

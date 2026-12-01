// Package config loads the server settings from flags and the environment.
package config

import (
	"flag"
	"fmt"
	"io"
)

const defaultRunAddress = ":8080"

// Config contains the settings needed to start Gophermart.
type Config struct {
	RunAddress           string
	DatabaseURI          string
	AccrualSystemAddress string
}

// Load reads flags from args and environment variables through lookupEnv.
// Explicit flags take precedence over environment values, including empty values.
// When unset, RunAddress defaults to ":8080" and the other fields default to empty strings.
func Load(args []string, lookupEnv func(string) (string, bool)) (Config, error) {
	runAddress, ok := lookupEnv("RUN_ADDRESS")
	if !ok {
		runAddress = defaultRunAddress
	}
	databaseURI, _ := lookupEnv("DATABASE_URI")
	accrualAddress, _ := lookupEnv("ACCRUAL_SYSTEM_ADDRESS")

	cfg := Config{
		RunAddress:           runAddress,
		DatabaseURI:          databaseURI,
		AccrualSystemAddress: accrualAddress,
	}
	flags := newFlagSet(&cfg, io.Discard)

	if err := flags.Parse(args); err != nil {
		return Config{}, fmt.Errorf("parse configuration flags: %w", err)
	}
	if flags.NArg() != 0 {
		return Config{}, fmt.Errorf("parse configuration flags: unexpected positional arguments")
	}

	return cfg, nil
}

// PrintUsage writes the supported flags and their built-in defaults to w.
func PrintUsage(w io.Writer) {
	cfg := Config{RunAddress: defaultRunAddress}
	newFlagSet(&cfg, w).Usage()
}

func newFlagSet(cfg *Config, output io.Writer) *flag.FlagSet {
	flags := flag.NewFlagSet("gophermart", flag.ContinueOnError)
	flags.SetOutput(output)
	flags.StringVar(&cfg.RunAddress, "a", cfg.RunAddress, "HTTP listen address")
	flags.StringVar(&cfg.DatabaseURI, "d", cfg.DatabaseURI, "PostgreSQL connection URI")
	flags.StringVar(&cfg.AccrualSystemAddress, "r", cfg.AccrualSystemAddress, "accrual service address")
	return flags
}

// Package config loads the server settings from flags and the environment.
package config

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"io"
	"strconv"
)

const defaultRunAddress = ":8080"

// ErrInvalidArguments indicates that the command-line arguments could not be parsed.
var ErrInvalidArguments = errors.New("invalid command-line arguments")

// Config contains the settings needed to start Gophermart.
type Config struct {
	RunAddress           string
	DatabaseURI          string
	AccrualSystemAddress string
	JWTSecret            string
	CookieSecure         bool
}

// Load reads flags from args and environment variables through lookupEnv.
// Explicit flags take precedence over environment values, including empty values.
// RunAddress defaults to ":8080" and CookieSecure defaults to false.
// If JWT_SECRET is empty, Load generates a fresh signing secret.
func Load(args []string, lookupEnv func(string) (string, bool)) (Config, error) {
	runAddress, ok := lookupEnv("RUN_ADDRESS")
	if !ok {
		runAddress = defaultRunAddress
	}
	databaseURI, _ := lookupEnv("DATABASE_URI")
	accrualAddress, _ := lookupEnv("ACCRUAL_SYSTEM_ADDRESS")
	jwtSecret, _ := lookupEnv("JWT_SECRET")

	cfg := Config{
		RunAddress:           runAddress,
		DatabaseURI:          databaseURI,
		AccrualSystemAddress: accrualAddress,
		JWTSecret:            jwtSecret,
	}
	flags := newFlagSet(&cfg, io.Discard)

	if err := flags.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return Config{}, err
		}
		return Config{}, fmt.Errorf("%w: %v", ErrInvalidArguments, err)
	}
	if flags.NArg() != 0 {
		return Config{}, fmt.Errorf("%w: unexpected positional arguments", ErrInvalidArguments)
	}
	if value, ok := lookupEnv("COOKIE_SECURE"); ok {
		secure, err := strconv.ParseBool(value)
		if err != nil {
			return Config{}, fmt.Errorf("%w: COOKIE_SECURE must be a boolean", ErrInvalidArguments)
		}
		cfg.CookieSecure = secure
	}
	if cfg.JWTSecret == "" {
		cfg.JWTSecret = generateJWTSecret()
	}

	return cfg, nil
}

func generateJWTSecret() string {
	var key [32]byte
	rand.Read(key[:])
	return hex.EncodeToString(key[:])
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

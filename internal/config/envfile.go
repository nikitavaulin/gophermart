package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"

	"github.com/joho/godotenv"
)

// LoadWithEnvFile loads configuration with an optional KEY=value file as a fallback.
// Flags and environment variables take precedence over values in the file.
func LoadWithEnvFile(args []string, path string, lookupEnv func(string) (string, bool)) (Config, error) {
	values, err := readEnvFile(path)
	if err != nil {
		return Config{}, err
	}

	return Load(args, func(key string) (string, bool) {
		if value, ok := lookupEnv(key); ok {
			return value, true
		}
		value, ok := values[key]
		return value, ok
	})
}

func readEnvFile(path string) (map[string]string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read environment file: %w", err)
	}

	values, err := godotenv.UnmarshalBytes(bytes.TrimPrefix(data, []byte("\ufeff")))
	if err != nil {
		// Parser errors can contain values from the file.
		return nil, fmt.Errorf("parse environment file %q: invalid dotenv syntax", path)
	}
	return values, nil
}

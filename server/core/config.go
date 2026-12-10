// Package core holds what every module stands on: config, logging and,
// later, the database.
package core

import (
	"fmt"
	"os"
)

// Config is read from environment variables (on the server, from the
// systemd EnvironmentFile). Secrets never go in here.
type Config struct {
	// Addr is where the HTTP server listens. On the server it stays on
	// loopback; Caddy is the only thing that reaches it.
	Addr string
	// Origin is the exact public origin, e.g. https://erid.ajay-v11.tech.
	Origin string
	// DataDir holds the SQLite database.
	DataDir string
}

// LoadConfig reads the config from the environment, with defaults for
// local development.
func LoadConfig() (Config, error) {
	c := Config{
		Addr:    env("ERID_ADDR", "127.0.0.1:8080"),
		Origin:  env("ERID_ORIGIN", "http://localhost:8080"),
		DataDir: env("ERID_DATA_DIR", "./data"),
	}
	if c.Addr == "" || c.Origin == "" || c.DataDir == "" {
		return c, fmt.Errorf("config: ERID_ADDR, ERID_ORIGIN and ERID_DATA_DIR must not be empty")
	}
	return c, nil
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return def
}

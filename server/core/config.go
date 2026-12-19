// Package core holds what every module stands on: config, logging and,
// later, the database.
package core

import (
	"fmt"
	"os"
	"time"
	_ "time/tzdata" // keep owner timezones available without host zoneinfo
)

// Config is read from environment variables (on the server, from the
// systemd EnvironmentFile). Secrets never go in here.
type Config struct {
	// Addr is where the HTTP server listens. On the server it stays on
	// loopback; Caddy is the only thing that reaches it.
	Addr string
	// Origin is the exact public origin, e.g. https://erid.ajay-v11.tech.
	Origin string
	// DataDir holds the SQLite database and journal photos.
	DataDir string
	// Timezone defines the owner's calendar day.
	Timezone *time.Location
	// BackupRecipientsFile holds the age public key(s) backups are
	// encrypted to. BackupSecretsFile holds the destinations' URLs and keys.
	// Either may be missing (dev): backups are then skipped with a warning.
	BackupRecipientsFile string
	BackupSecretsFile    string
	// MasterKeyFile holds the key that seals API keys (see core.Box). When
	// it is missing, the AI models module is off.
	MasterKeyFile string
}

// LoadConfig reads the config from the environment, with defaults for
// local development.
func LoadConfig() (Config, error) {
	c := Config{
		Addr:    env("ERID_ADDR", "127.0.0.1:8080"),
		Origin:  env("ERID_ORIGIN", "http://localhost:8080"),
		DataDir: env("ERID_DATA_DIR", "./data"),

		BackupRecipientsFile: env("ERID_BACKUP_RECIPIENTS_FILE", "/etc/erid/backup.agepub"),
		BackupSecretsFile:    env("ERID_BACKUP_SECRETS_FILE", "/etc/erid/backup.env"),
		MasterKeyFile:        env("ERID_MASTER_KEY_FILE", "/etc/erid/master.key"),
	}
	if c.Addr == "" || c.Origin == "" || c.DataDir == "" {
		return c, fmt.Errorf("config: ERID_ADDR, ERID_ORIGIN and ERID_DATA_DIR must not be empty")
	}
	tz := env("ERID_TZ", "Asia/Kolkata")
	if tz == "" || tz == "Local" {
		return c, fmt.Errorf("config: ERID_TZ must name an explicit timezone")
	}
	loc, err := time.LoadLocation(tz)
	if err != nil {
		return c, fmt.Errorf("config: invalid ERID_TZ: %w", err)
	}
	c.Timezone = loc
	return c, nil
}

func env(key, def string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}
	return def
}

package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"maps"
	"os"
	"slices"

	"github.com/ajay-v11/erid/server/backup"
	"github.com/ajay-v11/erid/server/core"
)

func newBackup(cfg core.Config, db *sql.DB, log *slog.Logger) *backup.Service {
	return backup.New(db, backup.Options{
		DataDir:        cfg.DataDir,
		RecipientsFile: cfg.BackupRecipientsFile,
		SecretsFile:    cfg.BackupSecretsFile,
		Log:            log,
	})
}

// backupCommand runs `erid backup now|status` against the server's
// database (same ERID_* env as the service).
func backupCommand(args []string) error {
	if len(args) != 1 || (args[0] != "now" && args[0] != "status") {
		return errors.New("usage: erid backup now | erid backup status")
	}
	cfg, err := core.LoadConfig()
	if err != nil {
		return err
	}
	db, err := core.OpenDB(cfg.DataDir)
	if err != nil {
		return err
	}
	defer db.Close()
	ctx := context.Background()
	if err := core.Migrate(ctx, db, backup.Migrations()); err != nil {
		return err
	}
	log := slog.New(slog.NewTextHandler(os.Stderr, nil))
	return runBackup(ctx, newBackup(cfg, db, log), args[0], cfg, os.Stdout)
}

func runBackup(ctx context.Context, svc *backup.Service, sub string, cfg core.Config, out io.Writer) error {
	if sub == "status" {
		st, err := svc.Status(ctx, 10)
		if err != nil {
			return err
		}
		backup.WriteStatus(out, st, cfg.Timezone)
		return nil
	}
	res, err := svc.Run(ctx)
	if err != nil {
		return err
	}
	fmt.Fprintf(out, "Backup done: %s (%d bytes) to", res.DBKey, res.DBBytes)
	for _, d := range slices.Sorted(maps.Keys(res.Dests)) {
		fmt.Fprintf(out, " %s (+%d photos)", d, res.Photos[d])
	}
	fmt.Fprintln(out)
	return nil
}

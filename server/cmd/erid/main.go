// Command erid is the whole Erid backend: `erid serve` runs the server and
// `erid auth ...` holds the admin commands (see `erid help`).
package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ajay-v11/erid/server/agent"
	"github.com/ajay-v11/erid/server/auth"
	"github.com/ajay-v11/erid/server/backup"
	"github.com/ajay-v11/erid/server/core"
	"github.com/ajay-v11/erid/server/journal"
	"github.com/ajay-v11/erid/server/models"
	"github.com/ajay-v11/erid/server/plans"
	"github.com/ajay-v11/erid/server/rocky"
	"github.com/ajay-v11/erid/server/webui"
)

const usage = `usage:
  erid serve                              run the server
  erid version
  erid auth add-device <code>             approve a device showing this pairing code
  erid auth devices                       list devices
  erid auth remove-device <id>            unpair a device and end its session
  erid auth setup                         print a one-time setup code (10 minutes)
  erid auth reset-signin --keep <id>      lost phone: clear every way in and session,
                                          unpair every device but <id>
  erid backup now                         take an encrypted backup now
  erid backup status                      last runs and each destination's last success
  erid master-key init                    create the master key file that seals API keys
                                          (ERID_MASTER_KEY_FILE); never overwrites one
  erid models <command>                   AI providers, keys (from stdin), catalogue, defaults,
                                          budget, USD→INR rate, usage; see erid models help
`

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stderr, nil))
	cmd := "serve"
	if len(os.Args) > 1 {
		cmd = os.Args[1]
	}
	var err error
	switch cmd {
	case "serve":
		err = serve(log)
	case "version":
		fmt.Println(core.Version)
	case "auth":
		err = authCommand(os.Args[2:])
	case "backup":
		err = backupCommand(os.Args[2:])
	case "master-key":
		err = masterKeyCommand(os.Args[2:])
	case "models":
		err = modelsCommand(os.Args[2:])
	case "help", "-h", "--help":
		fmt.Print(usage)
	default:
		fmt.Fprint(os.Stderr, usage)
		os.Exit(2)
	}
	if err != nil {
		if cmd == "auth" || cmd == "backup" || cmd == "master-key" || cmd == "models" {
			fmt.Fprintln(os.Stderr, "erid:", err)
		} else {
			log.Error("exit", "err", err)
		}
		os.Exit(1)
	}
}

// open loads the config, opens and migrates the database and builds the
// auth service. The CLI and the server open the same SQLite file this way.
func open(log *slog.Logger) (core.Config, *sql.DB, *auth.Service, error) {
	cfg, err := core.LoadConfig()
	if err != nil {
		return cfg, nil, nil, err
	}
	db, err := core.OpenDB(cfg.DataDir)
	if err != nil {
		return cfg, nil, nil, err
	}
	if err := core.Migrate(context.Background(), db, auth.Migrations()); err != nil {
		db.Close()
		return cfg, nil, nil, err
	}
	svc, err := auth.New(db, auth.Options{Origin: cfg.Origin, Log: log})
	if err != nil {
		db.Close()
		return cfg, nil, nil, err
	}
	return cfg, db, svc, nil
}

func serve(log *slog.Logger) error {
	cfg, db, authSvc, err := open(log)
	if err != nil {
		return err
	}
	defer db.Close()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := core.Migrate(ctx, db, journal.Migrations(), plans.Migrations(), backup.Migrations(), models.Migrations(), agent.Migrations(), rocky.Migrations()); err != nil {
		return err
	}
	journalSvc, err := journal.New(db, journal.Options{DataDir: cfg.DataDir, Timezone: cfg.Timezone, Log: log})
	if err != nil {
		return err
	}
	plansSvc, err := plans.New(db, plans.Options{Timezone: cfg.Timezone, Log: log})
	if err != nil {
		return err
	}
	modelsSvc := openModels(cfg, db, log)
	rockySvc, err := rocky.New(db, cfg.DataDir, cfg.Timezone, modelsSvc, log, rocky.Modules{Plans: plansSvc, Journal: journalSvc})
	if err != nil {
		return err
	}
	go authSvc.RunPruner(ctx, 10*time.Minute)
	go journalSvc.RunPhotoPruner(ctx, 10*time.Minute)
	go newBackup(cfg, db, log).RunLoop(ctx, 3*time.Minute, time.Hour)

	// Rocky's replies stream over long-lived requests. Stop its turns as
	// shutdown starts: partial replies are saved and the streams end, so
	// the HTTP server isn't left waiting on them.
	stopRocky := func() error {
		drain, cancel := context.WithTimeout(context.Background(), 4*time.Second)
		defer cancel()
		return rockySvc.Shutdown(drain)
	}
	err = core.Serve(ctx, cfg.Addr, newHandler(authSvc, journalSvc, plansSvc, modelsSvc, rockySvc), log,
		func() { _ = stopRocky() })
	return errors.Join(err, stopRocky())
}

// openModels starts the AI models module, or returns nil (off) when there
// is no usable master key. The rest of the app runs either way.
func openModels(cfg core.Config, db *sql.DB, log *slog.Logger) *models.Service {
	box, err := core.LoadBox(cfg.MasterKeyFile)
	if errors.Is(err, core.ErrNoMasterKey) {
		log.Warn("models: off, no master key file (erid master-key init)", "path", cfg.MasterKeyFile)
		return nil
	}
	if err != nil {
		log.Error("models: off, master key unusable", "path", cfg.MasterKeyFile, "err", err)
		return nil
	}
	svc, err := models.New(db, models.Options{Box: box, Timezone: cfg.Timezone, Log: log})
	if err != nil {
		log.Error("models: off", "err", err)
		return nil
	}
	return svc
}

func masterKeyCommand(args []string) error {
	if len(args) != 1 || args[0] != "init" {
		return errors.New("usage: erid master-key init")
	}
	cfg, err := core.LoadConfig()
	if err != nil {
		return err
	}
	if err := core.WriteMasterKey(cfg.MasterKeyFile); err != nil {
		return err
	}
	fmt.Printf("master key written to %s (mode 0640)\n", cfg.MasterKeyFile)
	fmt.Println("Keep a copy in the break-glass kit: without it, saved API keys can't be read.")
	return nil
}

// newHandler mounts every module's routes. modelsSvc may be nil (module off).
func newHandler(authSvc *auth.Service, journalSvc *journal.Service, plansSvc *plans.Service, modelsSvc *models.Service, rockySvc *rocky.Service) http.Handler {
	mux := core.NewMux()
	authSvc.Routes(mux)
	journalSvc.Routes(mux, authSvc)
	plansSvc.Routes(mux, authSvc)
	rockySvc.Routes(mux, authSvc)
	if modelsSvc != nil {
		modelsSvc.Routes(mux, authSvc)
	}
	// The web app, for every path the API and /healthz don't claim.
	mux.Handle("/", webui.Handler())
	return auth.CSRF(authSvc.Origin())(mux)
}

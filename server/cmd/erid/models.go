package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/ajay-v11/erid/server/core"
	"github.com/ajay-v11/erid/server/models"
)

const modelsUsage = `usage: erid models <command>
  providers                                     list providers (keys masked)
  add-provider <name> <kind> <base-url>         add a provider, or update its URL and key;
                                                kind: openai, sarvam or anthropic;
                                                the API key is read from stdin
  set-key <provider>                            replace a provider's key (stdin)
  remove-provider <provider>                    remove a provider and its catalogue models
                                                (refused while a profile uses one of them)
  test <provider> [<model>]                     check the key: list models (free), or send a
                                                tiny chat to a catalogue model (a few tokens)
  catalogue                                     list catalogue models
  add-model <provider> <model> [flags]          add a catalogue model, or update it; flags:
      --name --context --max-output --temperature --tools=false --vision
      --request '<json>' --currency USD|INR --input --cached --output (per million tokens)
  defaults                                      each profile's model and fallback
  set-default <profile> <provider> <model>      profiles: main, private, nightly_plan, summaries
  set-fallback <profile> <provider> <model>     the model used when the default fails first
  set-budget <rupees|none>                      monthly budget (warns at 80%)
  set-rate <usd-inr>                            rupees per US dollar, for USD prices and costs
  usage                                         today, this month, per model, budget
`

func modelsCommand(args []string) error {
	if len(args) == 0 || args[0] == "help" {
		fmt.Print(modelsUsage)
		return nil
	}
	cfg, err := core.LoadConfig()
	if err != nil {
		return err
	}
	box, err := core.LoadBox(cfg.MasterKeyFile)
	if errors.Is(err, core.ErrNoMasterKey) {
		return fmt.Errorf("no master key at %s; create it first (erid master-key init, or see deploy/erid.env.example)", cfg.MasterKeyFile)
	}
	if err != nil {
		return err
	}
	db, err := core.OpenDB(cfg.DataDir)
	if err != nil {
		return err
	}
	defer db.Close()
	ctx := context.Background()
	if err := core.Migrate(ctx, db, models.Migrations()); err != nil {
		return err
	}
	svc, err := models.New(db, models.Options{Box: box, Timezone: cfg.Timezone, Log: slog.New(slog.DiscardHandler)})
	if err != nil {
		return err
	}
	return runModels(ctx, svc, args, os.Stdin, os.Stdout)
}

// runModels runs one `erid models` subcommand. API keys come from in and
// are never written to out.
func runModels(ctx context.Context, svc *models.Service, args []string, in io.Reader, out io.Writer) error {
	usage := func(u string) error { return errors.New("usage: erid models " + u) }
	switch args[0] {
	case "providers":
		ps, err := svc.Providers(ctx)
		if err != nil {
			return err
		}
		tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "ID\tNAME\tKIND\tBASE URL\tKEY\tLAST TEST")
		for _, p := range ps {
			test := "never"
			if p.Test != nil {
				test = "ok"
				if !p.Test.OK {
					test = "failed: " + p.Test.Error
				}
				test += " (" + p.Test.At.Local().Format(time.DateTime) + ")"
			}
			fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%s\t%s\n", p.ID, p.Name, p.Kind, p.BaseURL, p.KeyHint, test)
		}
		return tw.Flush()

	case "add-provider":
		if len(args) != 4 {
			return usage("add-provider <name> <kind> <base-url>  (API key on stdin)")
		}
		key, err := readKey(in, out)
		if err != nil {
			return err
		}
		name, kind, base := args[1], args[2], args[3]
		if p, err := providerByName(ctx, svc, name); err == nil {
			if p.Kind != kind {
				return fmt.Errorf("provider %q exists with kind %s; delete it first to change the kind", name, p.Kind)
			}
			p, err = svc.UpdateProvider(ctx, p.ID, models.ProviderInput{BaseURL: &base, APIKey: &key})
			if err != nil {
				return err
			}
			fmt.Fprintf(out, "Updated provider %s (%d), key %s.\n", p.Name, p.ID, p.KeyHint)
			return nil
		}
		p, err := svc.CreateProvider(ctx, models.ProviderInput{Name: &name, Kind: &kind, BaseURL: &base, APIKey: &key})
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Added provider %s (%d), key %s.\n", p.Name, p.ID, p.KeyHint)
		return nil

	case "set-key":
		if len(args) != 2 {
			return usage("set-key <provider>  (API key on stdin)")
		}
		p, err := providerByName(ctx, svc, args[1])
		if err != nil {
			return err
		}
		key, err := readKey(in, out)
		if err != nil {
			return err
		}
		if p, err = svc.UpdateProvider(ctx, p.ID, models.ProviderInput{APIKey: &key}); err != nil {
			return err
		}
		fmt.Fprintf(out, "Saved the key for %s: %s.\n", p.Name, p.KeyHint)
		return nil

	case "remove-provider":
		if len(args) != 2 {
			return usage("remove-provider <provider>")
		}
		p, err := providerByName(ctx, svc, args[1])
		if err != nil {
			return err
		}
		cat, err := svc.Models(ctx)
		if err != nil {
			return err
		}
		for _, m := range cat {
			if m.ProviderID == p.ID {
				if err := svc.DeleteModel(ctx, m.ID); err != nil {
					return fmt.Errorf("%s/%s: %w", p.Name, m.Model, err)
				}
			}
		}
		if err := svc.DeleteProvider(ctx, p.ID); err != nil {
			return err
		}
		fmt.Fprintf(out, "Removed provider %s.\n", p.Name)
		return nil

	case "test":
		if len(args) != 2 && len(args) != 3 {
			return usage("test <provider> [<model>]")
		}
		p, err := providerByName(ctx, svc, args[1])
		if err != nil {
			return err
		}
		var modelID int64
		if len(args) == 3 {
			m, err := modelByName(ctx, svc, p.Name, args[2])
			if err != nil {
				return err
			}
			modelID = m.ID
		}
		res, err := svc.TestProvider(ctx, p.ID, modelID)
		if err != nil {
			return err
		}
		if !res.OK {
			return fmt.Errorf("%s: test failed: %s", p.Name, res.Error)
		}
		what := "chat ok"
		if modelID == 0 {
			what = fmt.Sprintf("key ok, %d models listed", res.ModelsFound)
		}
		fmt.Fprintf(out, "%s: %s (%d ms).\n", p.Name, what, res.LatencyMS)
		return nil

	case "catalogue":
		ms, err := svc.Models(ctx)
		if err != nil {
			return err
		}
		tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "ID\tPROVIDER\tMODEL\tNAME\tCONTEXT\tPRICE IN/CACHED/OUT PER M\tTOOLS\tVISION\tREQUEST")
		for _, m := range ms {
			req, _ := json.Marshal(m.Request)
			fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%d\t%s\t%v\t%v\t%s\n", m.ID, m.ProviderName, m.Model, m.Name,
				m.ContextWindow, prices(m), m.Tools, m.Vision, req)
		}
		return tw.Flush()

	case "add-model":
		if len(args) < 3 {
			return usage("add-model <provider> <model> [flags]")
		}
		p, err := providerByName(ctx, svc, args[1])
		if err != nil {
			return err
		}
		in, err := modelFlags(args[3:], out)
		if err != nil {
			return err
		}
		model := args[2]
		in.Model = &model
		if m, err := modelByName(ctx, svc, p.Name, model); err == nil {
			if m, err = svc.UpdateModel(ctx, m.ID, in); err != nil {
				return err
			}
			fmt.Fprintf(out, "Updated %s/%s (%d): %s.\n", p.Name, m.Model, m.ID, prices(m))
			return nil
		}
		in.ProviderID = &p.ID
		m, err := svc.CreateModel(ctx, in)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Added %s/%s (%d): %s.\n", p.Name, m.Model, m.ID, prices(m))
		return nil

	case "defaults":
		ds, err := svc.Defaults(ctx)
		if err != nil {
			return err
		}
		names := map[int64]string{}
		ms, err := svc.Models(ctx)
		if err != nil {
			return err
		}
		for _, m := range ms {
			names[m.ID] = m.ProviderName + "/" + m.Model
		}
		show := func(id *int64) string {
			if id == nil {
				return "-"
			}
			return names[*id]
		}
		tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "PROFILE\tMODEL\tFALLBACK")
		for _, d := range ds {
			fmt.Fprintf(tw, "%s\t%s\t%s\n", d.Profile, show(d.ModelID), show(d.FallbackID))
		}
		return tw.Flush()

	case "set-default", "set-fallback":
		if len(args) != 4 {
			return usage(args[0] + " <profile> <provider> <model>")
		}
		m, err := modelByName(ctx, svc, args[2], args[3])
		if err != nil {
			return err
		}
		d, err := svc.Default(ctx, args[1])
		if err != nil {
			return fmt.Errorf("unknown profile %q (main, private, nightly_plan, summaries)", args[1])
		}
		model, fallback := d.ModelID, d.FallbackID
		if args[0] == "set-default" {
			model = &m.ID
			if fallback != nil && *fallback == m.ID {
				fallback = nil
			}
		} else {
			fallback = &m.ID
		}
		if _, err := svc.SetDefault(ctx, args[1], model, fallback); err != nil {
			return err
		}
		what := "model"
		if args[0] == "set-fallback" {
			what = "fallback"
		}
		fmt.Fprintf(out, "%s %s: %s/%s.\n", args[1], what, m.ProviderName, m.Model)
		return nil

	case "set-budget":
		if len(args) != 2 {
			return usage("set-budget <rupees|none>")
		}
		var limit *float64
		if args[1] != "none" {
			v, err := strconv.ParseFloat(strings.TrimPrefix(args[1], "₹"), 64)
			if err != nil {
				return errors.New("the budget is a number of rupees, or none")
			}
			limit = &v
		}
		if err := svc.SetBudget(ctx, limit); err != nil {
			return err
		}
		if limit == nil {
			fmt.Fprintln(out, "Budget removed.")
		} else {
			fmt.Fprintf(out, "Monthly budget: ₹%s (warning at %.0f%%).\n", rupees(*limit), models.BudgetWarnAt*100)
		}
		return nil

	case "set-rate":
		if len(args) != 2 {
			return usage("set-rate <rupees per US dollar>")
		}
		v, err := strconv.ParseFloat(args[1], 64)
		if err != nil {
			return errors.New("the rate is a number of rupees per US dollar")
		}
		if err := svc.SetUSDINR(ctx, v); err != nil {
			return err
		}
		fmt.Fprintf(out, "USD→INR: ₹%s per dollar.\n", rupees(v))
		return nil

	case "usage":
		s, err := svc.Summary(ctx)
		if err != nil {
			return err
		}
		line := func(label string, t models.Totals) {
			fmt.Fprintf(out, "%-11s ₹%s  %d requests, %d errors, %d tokens in (%d cached), %d out", label,
				rupees(t.CostINR), t.Requests, t.Errors, t.TokensIn, t.TokensCached, t.TokensOut)
			if t.Unconverted > 0 {
				fmt.Fprintf(out, ", %d in USD not converted (no rate)", t.Unconverted)
			}
			fmt.Fprintln(out)
		}
		line("Today "+s.Day[5:], s.Today)
		line("Month "+s.Month, s.ThisMonth)
		b := s.Budget
		switch {
		case b.MonthlyINR == nil:
			fmt.Fprintln(out, "Budget      none")
		default:
			state := ""
			if b.Over {
				state = "  OVER"
			} else if b.Warn {
				state = "  WARNING"
			}
			pct := ""
			if b.Fraction != nil {
				pct = fmt.Sprintf(" (%.0f%%)", *b.Fraction*100)
			}
			fmt.Fprintf(out, "Budget      ₹%s of ₹%s%s%s\n", rupees(b.SpentINR), rupees(*b.MonthlyINR), pct, state)
		}
		if b.USDINR != nil {
			fmt.Fprintf(out, "USD→INR     ₹%s\n", rupees(*b.USDINR))
		} else {
			fmt.Fprintln(out, "USD→INR     not set (erid models set-rate)")
		}
		if len(s.PerModel) > 0 {
			fmt.Fprintln(out, "\nThis month by model:")
			tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
			for _, m := range s.PerModel {
				fmt.Fprintf(tw, "  %s/%s\t₹%s\t%d requests\t%d errors\n", m.Provider, m.Model, rupees(m.CostINR), m.Requests, m.Errors)
			}
			return tw.Flush()
		}
		return nil
	}
	return fmt.Errorf("unknown subcommand %q; see `erid models help`", args[0])
}

// readKey reads an API key from in. On a terminal it turns echo off first;
// the key itself is never printed.
func readKey(in io.Reader, out io.Writer) (string, error) {
	if f, ok := in.(*os.File); ok {
		if st, err := f.Stat(); err == nil && st.Mode()&os.ModeCharDevice != 0 {
			fmt.Fprint(out, "API key (hidden): ")
			if stty("-echo") == nil {
				defer func() { _ = stty("echo"); fmt.Fprintln(out) }()
			}
		}
	}
	line, err := bufio.NewReader(io.LimitReader(in, 4096)).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	key := strings.TrimSpace(line)
	if key == "" {
		return "", errors.New("no API key on stdin; pipe it in, e.g. printenv XAI_API_KEY | erid models set-key xai")
	}
	return key, nil
}

func stty(arg string) error {
	cmd := exec.Command("stty", arg)
	cmd.Stdin = os.Stdin
	return cmd.Run()
}

func providerByName(ctx context.Context, svc *models.Service, name string) (models.Provider, error) {
	ps, err := svc.Providers(ctx)
	if err != nil {
		return models.Provider{}, err
	}
	for _, p := range ps {
		if p.Name == name {
			return p, nil
		}
	}
	return models.Provider{}, fmt.Errorf("no provider named %q; see `erid models providers`", name)
}

func modelByName(ctx context.Context, svc *models.Service, provider, model string) (models.Model, error) {
	ms, err := svc.Models(ctx)
	if err != nil {
		return models.Model{}, err
	}
	for _, m := range ms {
		if m.ProviderName == provider && m.Model == model {
			return m, nil
		}
	}
	return models.Model{}, fmt.Errorf("no catalogue model %s/%s; see `erid models catalogue`", provider, model)
}

// modelFlags reads add-model's flags; only the flags given are set.
func modelFlags(args []string, out io.Writer) (models.ModelInput, error) {
	var in models.ModelInput
	fs := flag.NewFlagSet("add-model", flag.ContinueOnError)
	fs.SetOutput(out)
	name := fs.String("name", "", "display name")
	ctxWin := fs.Int("context", 0, "context window in tokens")
	maxOut := fs.Int("max-output", 0, "max output tokens")
	temp := fs.Float64("temperature", 0, "default temperature")
	tools := fs.Bool("tools", true, "supports tool calls")
	vision := fs.Bool("vision", false, "accepts images")
	request := fs.String("request", "", "JSON object merged into every request")
	currency := fs.String("currency", "", "USD or INR")
	input := fs.Float64("input", 0, "price per million uncached input tokens")
	cached := fs.Float64("cached", 0, "price per million cached input tokens")
	output := fs.Float64("output", 0, "price per million output tokens")
	if err := fs.Parse(args); err != nil {
		return in, err
	}
	if fs.NArg() > 0 {
		return in, fmt.Errorf("unexpected argument %q (flags go after the model)", fs.Arg(0))
	}
	var bad error
	fs.Visit(func(f *flag.Flag) {
		switch f.Name {
		case "name":
			in.Name = name
		case "context":
			in.ContextWindow = ctxWin
		case "max-output":
			in.MaxOutputTokens = maxOut
		case "temperature":
			in.Temperature = temp
		case "tools":
			in.Tools = tools
		case "vision":
			in.Vision = vision
		case "request":
			in.Request = map[string]any{}
			if err := json.Unmarshal([]byte(*request), &in.Request); err != nil {
				bad = errors.New("--request must be a JSON object")
			}
		case "currency":
			in.PriceCurrency = currency
		case "input":
			in.PriceInput = input
		case "cached":
			in.PriceCached = cached
		case "output":
			in.PriceOutput = output
		}
	})
	return in, bad
}

func prices(m models.Model) string {
	if m.PriceInput == nil || m.PriceOutput == nil {
		return "no prices"
	}
	sym := "$"
	if m.PriceCurrency == models.CurrencyINR {
		sym = "₹"
	}
	cached := "="
	if m.PriceCached != nil {
		cached = sym + strconv.FormatFloat(*m.PriceCached, 'f', -1, 64)
	}
	return fmt.Sprintf("%s%s / %s / %s%s", sym, strconv.FormatFloat(*m.PriceInput, 'f', -1, 64), cached,
		sym, strconv.FormatFloat(*m.PriceOutput, 'f', -1, 64))
}

// rupees shows small amounts with enough digits to be useful.
func rupees(v float64) string {
	if v != 0 && v < 1 {
		return strconv.FormatFloat(v, 'f', 4, 64)
	}
	return strconv.FormatFloat(v, 'f', 2, 64)
}

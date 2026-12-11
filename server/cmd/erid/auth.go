package main

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/ajay-v11/erid/server/auth"
)

func authCommand(args []string) error {
	// The CLI's own events go to auth_attempts; keep stderr for the person.
	_, db, svc, err := open(slog.New(slog.DiscardHandler))
	if err != nil {
		return err
	}
	defer db.Close()
	return runAuth(context.Background(), svc, args, os.Stdin, os.Stdout)
}

// runAuth runs one `erid auth` subcommand. Prompts read from in.
func runAuth(ctx context.Context, svc *auth.Service, args []string, in io.Reader, out io.Writer) error {
	if len(args) == 0 {
		return errors.New("missing subcommand; see `erid help`")
	}
	stdin := bufio.NewReader(in)
	switch args[0] {
	case "add-device":
		if len(args) != 2 {
			return errors.New("usage: erid auth add-device <code>")
		}
		d, err := svc.PendingDevice(ctx, args[1])
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Device asking to pair:\n  browser  %s\n  IP       %s\n  asked    %s\n",
			d.UserAgent, d.IP, d.CreatedAt.Local().Format(time.DateTime))
		if !confirm(stdin, out, "Add this device?") {
			fmt.Fprintln(out, "Not added.")
			return nil
		}
		// Approve exactly the device shown, and only while it still waits
		// with this code.
		if err := svc.ApproveDevice(ctx, d.ID, args[1]); err != nil {
			return err
		}
		fmt.Fprintf(out, "Added as device %d.\n", d.ID)
		return nil

	case "devices":
		ds, err := svc.Devices(ctx)
		if err != nil {
			return err
		}
		tw := tabwriter.NewWriter(out, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "ID\tSTATUS\tSIGNED IN\tLAST SEEN\tIP\tBROWSER")
		for _, d := range ds {
			status := "paired"
			switch {
			case d.PairedAt != nil:
			case d.PairExpiry != nil:
				status = "waiting"
			default:
				status = "code expired"
			}
			signed := "no"
			if d.SignedIn {
				signed = "yes"
			}
			fmt.Fprintf(tw, "%d\t%s\t%s\t%s\t%s\t%s\n", d.ID, status, signed,
				d.LastSeenAt.Local().Format(time.DateTime), d.IP, d.UserAgent)
		}
		return tw.Flush()

	case "remove-device":
		if len(args) != 2 {
			return errors.New("usage: erid auth remove-device <id>")
		}
		id, err := strconv.ParseInt(args[1], 10, 64)
		if err != nil {
			return errors.New("the device id is a number; see `erid auth devices`")
		}
		if err := svc.RemoveDevice(ctx, id); err != nil {
			return err
		}
		fmt.Fprintf(out, "Removed device %d.\n", id)
		return nil

	case "setup":
		code, exp, err := svc.CreateSetupCode(ctx)
		if err != nil {
			return err
		}
		fmt.Fprintf(out, "Setup code: %s\nWorks once, on one paired device, until %s.\n",
			code, exp.Local().Format(time.TimeOnly))
		return nil

	case "reset-signin":
		fs := flag.NewFlagSet("reset-signin", flag.ContinueOnError)
		fs.SetOutput(out)
		keep := fs.Int64("keep", 0, "id of the device to keep paired")
		if err := fs.Parse(args[1:]); err != nil {
			return err
		}
		if *keep == 0 {
			return errors.New("usage: erid auth reset-signin --keep <device-id>")
		}
		fmt.Fprintf(out, "This clears every passkey, the password and the authenticator, ends every session,\n"+
			"and unpairs every device except %d. Then run `erid auth setup` again.\n", *keep)
		if !confirm(stdin, out, "Reset sign-in?") {
			fmt.Fprintln(out, "Nothing changed.")
			return nil
		}
		if err := svc.ResetSignin(ctx, *keep); err != nil {
			return err
		}
		fmt.Fprintln(out, "Sign-in reset. Next: erid auth setup")
		return nil
	}
	return fmt.Errorf("unknown subcommand %q; see `erid help`", args[0])
}

func confirm(in *bufio.Reader, out io.Writer, q string) bool {
	fmt.Fprintf(out, "%s [y/N] ", q)
	line, _ := in.ReadString('\n')
	a := strings.ToLower(strings.TrimSpace(line))
	return a == "y" || a == "yes"
}

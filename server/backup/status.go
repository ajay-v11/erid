package backup

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"text/tabwriter"
	"time"
)

// Run is one recorded backup run.
type Run struct {
	ID       int64
	Started  time.Time
	Finished time.Time
	OK       bool
	Detail   Result
}

// Status is what `erid backup status` shows.
type Status struct {
	Runs     []Run                // newest first
	LastOK   map[string]time.Time // per destination, within the kept 30 days
	Recorded int                  // runs kept
}

// Status returns the last n runs and each destination's last success.
func (s *Service) Status(ctx context.Context, n int) (Status, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, started_at, finished_at, ok, detail FROM backup_runs ORDER BY started_at DESC, id DESC`)
	if err != nil {
		return Status{}, err
	}
	defer rows.Close()
	st := Status{LastOK: map[string]time.Time{}}
	for rows.Next() {
		var r Run
		var started, finished int64
		var detail string
		if err := rows.Scan(&r.ID, &started, &finished, &r.OK, &detail); err != nil {
			return Status{}, err
		}
		r.Started, r.Finished = time.Unix(started, 0), time.Unix(finished, 0)
		_ = json.Unmarshal([]byte(detail), &r.Detail)
		r.Detail.OK = r.OK
		for dest, v := range r.Detail.Dests {
			if _, seen := st.LastOK[dest]; !seen && v == "ok" {
				st.LastOK[dest] = r.Finished
			}
		}
		st.Recorded++
		if len(st.Runs) < n {
			st.Runs = append(st.Runs, r)
		}
	}
	return st, rows.Err()
}

// WriteStatus prints st for a person, times in loc.
func WriteStatus(w io.Writer, st Status, loc *time.Location) {
	if st.Recorded == 0 {
		fmt.Fprintln(w, "No backup runs recorded in the last 30 days.")
		return
	}
	const layout = "2006-01-02 15:04:05"
	fmt.Fprintln(w, "Last success per destination:")
	tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	dests := map[string]bool{}
	for _, r := range st.Runs {
		for d := range r.Detail.Dests {
			dests[d] = true
		}
	}
	for d := range st.LastOK {
		dests[d] = true
	}
	names := make([]string, 0, len(dests))
	for d := range dests {
		names = append(names, d)
	}
	sort.Strings(names)
	for _, d := range names {
		if t, ok := st.LastOK[d]; ok {
			fmt.Fprintf(tw, "  %s\t%s\t(%s ago)\n", d, t.In(loc).Format(layout), time.Since(t).Round(time.Minute))
		} else {
			fmt.Fprintf(tw, "  %s\tnone in the last 30 days\t\n", d)
		}
	}
	tw.Flush()

	fmt.Fprintf(w, "\nLast %d of %d runs:\n", len(st.Runs), st.Recorded)
	tw = tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	for _, r := range st.Runs {
		state := "ok"
		if !r.OK {
			state = "FAILED"
		}
		var parts []string
		if r.Detail.DBKey != "" {
			parts = append(parts, r.Detail.DBKey)
		}
		ds := make([]string, 0, len(r.Detail.Dests))
		for d := range r.Detail.Dests {
			ds = append(ds, d)
		}
		sort.Strings(ds)
		for _, d := range ds {
			p := d + " " + r.Detail.Dests[d]
			if c := r.Detail.Photos[d]; c > 0 {
				p += fmt.Sprintf(" (+%d photos)", c)
			}
			parts = append(parts, p)
		}
		if r.Detail.Error != "" {
			parts = append(parts, "error: "+r.Detail.Error)
		}
		fmt.Fprintf(tw, "  %s\t%s\t%ds\t%s\n", r.Started.In(loc).Format(layout), state,
			int(r.Finished.Sub(r.Started).Seconds()), strings.Join(parts, "; "))
	}
	tw.Flush()
}

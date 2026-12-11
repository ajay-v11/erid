package backup

import (
	"bufio"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"sort"
	"strings"
)

// secrets is the parsed backup.env. None of it is ever logged.
type secrets map[string]string

var secretKeys = []string{
	"ORACLE_PAR_URL",
	"R2_ACCOUNT_ID", "R2_BUCKET", "R2_ACCESS_KEY_ID", "R2_SECRET_ACCESS_KEY",
	"HEALTHCHECK_URL",
}

// loadSecrets reads KEY=VALUE lines (blank lines and # comments skipped,
// an "export " prefix and surrounding quotes allowed). A missing file is
// not an error: it yields no secrets and missing=true.
func loadSecrets(path string) (s secrets, missing bool, err error) {
	s = secrets{}
	if path == "" {
		return s, true, nil
	}
	f, err := os.Open(path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, true, nil
	}
	if err != nil {
		return s, false, fmt.Errorf("open secrets file: %w", err)
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	n := 0
	for sc.Scan() {
		n++
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		k, v, ok := strings.Cut(line, "=")
		if !ok {
			// Never echo the line: it may hold a secret.
			return s, false, fmt.Errorf("secrets file line %d: want KEY=VALUE", n)
		}
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if len(v) >= 2 && (v[0] == '"' && v[len(v)-1] == '"' || v[0] == '\'' && v[len(v)-1] == '\'') {
			v = v[1 : len(v)-1]
		}
		s[k] = v
	}
	if err := sc.Err(); err != nil {
		return s, false, fmt.Errorf("read secrets file: %w", err)
	}
	return s, false, nil
}

// redactor scrubs every secret value (and the long, secret parts of the
// URLs) out of a string before it reaches a log or the database.
type redactor []string

func newRedactor(s secrets) redactor {
	var r redactor
	for _, k := range secretKeys {
		v := s[k]
		if v == "" {
			continue
		}
		r = append(r, v)
		if strings.Contains(v, "://") {
			// Also each path segment of a URL (PAR tokens, check UUIDs),
			// in case a library prints part of it.
			rest := v[strings.Index(v, "://")+3:]
			for _, seg := range strings.FieldsFunc(rest, func(c rune) bool { return c == '/' || c == '?' || c == '&' || c == '=' }) {
				if len(seg) >= 16 {
					r = append(r, seg)
				}
			}
		}
	}
	// Longest first, so a URL goes before its own segments.
	sort.Slice(r, func(i, j int) bool { return len(r[i]) > len(r[j]) })
	return r
}

func (r redactor) String(s string) string {
	for _, v := range r {
		s = strings.ReplaceAll(s, v, "[redacted]")
	}
	return s
}

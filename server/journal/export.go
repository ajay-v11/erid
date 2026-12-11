package journal

import (
	"archive/zip"
	"context"
	"fmt"
	"io"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/ajay-v11/erid/server/api"
)

const exportPrefix = ".export-"

var moodWords = [...]string{"Heavy", "Low", "Okay", "Good", "Bright"}

var photoExtensions = map[string]string{
	"image/jpeg": ".jpg", "image/png": ".png", "image/webp": ".webp", "image/heic": ".heic",
}

func (s *Service) handleExport(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodHead {
		exportHeaders(w)
		return
	}
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(10 * time.Minute))
	// Stage the ZIP before sending headers so an incomplete archive never
	// masquerades as a successful export.
	f, err := os.CreateTemp(s.photoDir, exportPrefix)
	if err != nil {
		s.respondErr(w, "stage export", err)
		return
	}
	defer os.Remove(f.Name())
	defer f.Close()
	if err := s.writeExport(r.Context(), f); err != nil {
		s.respondErr(w, "export journal", err)
		return
	}
	exportHeaders(w)
	http.ServeContent(w, r, "", time.Time{}, f)
}

func exportHeaders(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="erid-journal.zip"`)
}

func (s *Service) writeExport(ctx context.Context, dst io.Writer) error {
	s.photos.Lock()
	defer s.photos.Unlock()
	days, err := s.readDays(ctx, "0001-01-01", "9999-12-31")
	if err != nil {
		return err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT p.id, p.mime FROM photos p JOIN moments m ON m.photo_id = p.id`)
	if err != nil {
		return err
	}
	names := make(map[string]string)
	if err := eachRow(rows, func() error {
		var id, mime string
		if err := rows.Scan(&id, &mime); err != nil {
			return err
		}
		names[id] = path.Join("photos", id+photoExtensions[mime])
		return nil
	}); err != nil {
		return err
	}
	dates := make([]string, 0, len(days))
	for date := range days {
		dates = append(dates, date)
	}
	slices.Sort(dates)
	z := zip.NewWriter(dst)
	for _, date := range dates {
		if err := ctx.Err(); err != nil {
			return err
		}
		file, err := z.Create(date + ".md")
		if err != nil {
			return err
		}
		if _, err := io.WriteString(file, dayMarkdown(days[date], names, s.tz)); err != nil {
			return err
		}
		for _, moment := range days[date].Moments {
			if moment.PhotoId != nil {
				id := *moment.PhotoId
				if err := s.addExportPhoto(z, id, names[id]); err != nil {
					return err
				}
			}
		}
	}
	return z.Close()
}

func (s *Service) addExportPhoto(z *zip.Writer, id, name string) error {
	f, err := os.Open(filepath.Join(s.photoDir, id))
	if err != nil {
		return err
	}
	defer f.Close()
	dst, err := z.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Store})
	if err != nil {
		return err
	}
	_, err = io.Copy(dst, f)
	return err
}

func dayMarkdown(day *api.JournalDay, photos map[string]string, tz *time.Location) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n", day.Day)
	if day.Entry != nil {
		fmt.Fprintf(&b, "\n%s\n", day.Entry.Text)
	}
	if day.Mood != nil {
		fmt.Fprintf(&b, "\n## Mood\n\n%s (%d/4)\n", moodWords[day.Mood.Value], day.Mood.Value)
		if day.Mood.Word != "" {
			fmt.Fprintf(&b, "\n%s\n", day.Mood.Word)
		}
	}
	if len(day.Moments) > 0 {
		b.WriteString("\n## Moments\n")
	}
	for _, moment := range day.Moments {
		fmt.Fprintf(&b, "\n### %s\n", time.Unix(moment.At, 0).In(tz).Format("15:04"))
		if moment.Text != "" {
			fmt.Fprintf(&b, "\n%s\n", moment.Text)
		}
		if moment.PhotoId != nil {
			fmt.Fprintf(&b, "\n![Moment photo](%s)\n", photos[*moment.PhotoId])
		}
	}
	return b.String()
}

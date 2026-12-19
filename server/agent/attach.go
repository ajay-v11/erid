package agent

import (
	"bytes"
	"encoding/base64"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"net/http"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	_ "image/gif"
	_ "image/png"

	xdraw "golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

// Attachment kinds.
const (
	KindImage = "image"
	KindText  = "text"
)

// MaxAttachmentBytes caps one upload.
const MaxAttachmentBytes = 20 << 20

// Attachment is an image or a text file the owner attached to a message.
// The bytes live in the Store; the model gets images as downscaled JPEG
// data URIs and text files inline (short ones) or as a note.
type Attachment struct {
	ID        string    `json:"id"`
	ChatID    int64     `json:"chat_id"`
	MessageID int64     `json:"message_id,omitempty"` // 0 until sent
	Kind      string    `json:"kind"`
	Mime      string    `json:"mime"`
	Name      string    `json:"name"`
	Bytes     int       `json:"bytes"`
	SHA256    string    `json:"sha256"`
	CreatedAt time.Time `json:"created_at"`

	// inline is a text file's content when it is short enough to send
	// whole (set by the engine before a request).
	inline string
}

func (a Attachment) promptBytes() int {
	if a.inline != "" {
		return len(a.inline)
	}
	return 80
}

func (a Attachment) promptText() string {
	if a.inline != "" {
		return fmt.Sprintf("[attached file %q]\n%s\n[end of %q]", a.Name, a.inline, a.Name)
	}
	return fmt.Sprintf("[attached file %q, id %s, %d bytes: too long to include; read it with attachment_read]", a.Name, a.ID, a.Bytes)
}

var textExts = map[string]string{
	".txt": "text/plain", ".md": "text/markdown", ".markdown": "text/markdown",
	".csv": "text/csv", ".tsv": "text/tab-separated-values", ".json": "application/json",
}

var imageMimes = map[string]bool{
	"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true,
}

// ErrUnsupported: not an image or text file the engine takes.
var ErrUnsupported = errors.New("unsupported attachment: send PNG, JPEG, GIF, WebP, or a txt, md, csv, tsv or json file")

// Sniff decides what an upload is from its bytes, and for text from its
// name too. Images are recognised by content, never by name. Ported from
// tin's attach package; tin's macOS sips fallback for HEIC is left behind.
func Sniff(name string, data []byte) (kind, mime string, err error) {
	if len(data) == 0 {
		return "", "", fmt.Errorf("%w (empty file)", ErrUnsupported)
	}
	if len(data) > MaxAttachmentBytes {
		return "", "", fmt.Errorf("attachment over %d MB", MaxAttachmentBytes>>20)
	}
	if m := http.DetectContentType(data); imageMimes[m] {
		if _, _, err := image.DecodeConfig(bytes.NewReader(data)); err != nil {
			return "", "", fmt.Errorf("%w (broken image: %v)", ErrUnsupported, err)
		}
		return KindImage, m, nil
	}
	if m, ok := textExts[strings.ToLower(filepath.Ext(name))]; ok && utf8.Valid(data) && !bytes.ContainsRune(data, 0) {
		return KindText, m, nil
	}
	return "", "", ErrUnsupported
}

// DataURI scales an image so its long side is at most maxPx and returns it
// as a JPEG data URI. Transparent areas become white.
func DataURI(data []byte, maxPx int) (string, error) {
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return "", err
	}
	img = downscale(img, maxPx)
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: 85}); err != nil {
		return "", err
	}
	return "data:image/jpeg;base64," + base64.StdEncoding.EncodeToString(buf.Bytes()), nil
}

func downscale(img image.Image, maxPx int) image.Image {
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if maxPx <= 0 || (w <= maxPx && h <= maxPx) {
		return flatten(img)
	}
	if w >= h {
		h = h * maxPx / w
		w = maxPx
	} else {
		w = w * maxPx / h
		h = maxPx
	}
	dst := image.NewRGBA(image.Rect(0, 0, max(w, 1), max(h, 1)))
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), img, b, draw.Over, nil)
	return dst
}

// flatten puts transparent images on white so JPEG doesn't turn them black.
func flatten(img image.Image) image.Image {
	b := img.Bounds()
	dst := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	draw.Draw(dst, dst.Bounds(), img, b.Min, draw.Over)
	return dst
}

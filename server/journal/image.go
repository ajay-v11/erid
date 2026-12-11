package journal

import (
	"bytes"
	"encoding/binary"
	"image"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
)

// Read dimensions from image headers without decoding pixels or changing the
// original bytes. WebP has no standard library image decoder.
func photoConfig(r *io.SectionReader) (string, int, int) {
	var header [30]byte
	n, _ := r.ReadAt(header[:], 0)
	mime := http.DetectContentType(header[:n])
	var w, h int
	switch {
	case mime == "image/jpeg" || mime == "image/png":
		cfg, _, err := image.DecodeConfig(r)
		if err == nil {
			w, h = cfg.Width, cfg.Height
		}
	case mime == "image/webp":
		if n >= 20 {
			w, h = webpSize(header[:n], r.Size())
		}
	}
	if w <= 0 || h <= 0 {
		return "", 0, 0
	}
	return mime, w, h
}

func webpSize(h []byte, size int64) (int, int) {
	chunkLen := int64(binary.LittleEndian.Uint32(h[16:20]))
	if int64(binary.LittleEndian.Uint32(h[4:8]))+8 != size || 20+chunkLen+chunkLen%2 > size {
		return 0, 0
	}
	switch string(h[12:16]) {
	case "VP8X":
		if len(h) >= 30 && chunkLen == 10 {
			return 1 + uint24(h[24:27]), 1 + uint24(h[27:30])
		}
	case "VP8L":
		if len(h) >= 25 && chunkLen >= 5 && h[20] == 0x2f && h[24]>>5 == 0 {
			bits := binary.LittleEndian.Uint32(h[21:25])
			return 1 + int(bits&0x3fff), 1 + int((bits>>14)&0x3fff)
		}
	case "VP8 ":
		if len(h) >= 30 && chunkLen >= 10 && h[20]&1 == 0 && bytes.Equal(h[23:26], []byte{0x9d, 0x01, 0x2a}) {
			return int(binary.LittleEndian.Uint16(h[26:28]) & 0x3fff), int(binary.LittleEndian.Uint16(h[28:30]) & 0x3fff)
		}
	}
	return 0, 0
}

func uint24(b []byte) int { return int(b[0]) | int(b[1])<<8 | int(b[2])<<16 }

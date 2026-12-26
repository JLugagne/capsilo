package domain

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"unicode/utf8"
)

const (
	sniffMarkupWindow = 1024
	sniffCodecWindow  = 4096
)

var markupMarkers = [][]byte{
	[]byte("<script"), []byte("<html"), []byte("<svg"), []byte("<!doctype"), []byte("<?xml"),
	[]byte("<iframe"), []byte("<object"), []byte("<embed"), []byte("<body"), []byte("<head"),
	[]byte("<meta"), []byte("<xml"), []byte("<xsl"), []byte("<!entity"), []byte("<math"),
	[]byte("<frameset"), []byte("<style"), []byte("<link"), []byte("<img"), []byte("<a "),
	[]byte("javascript:"),
}

func containsMarkup(window []byte) bool {
	lower := bytes.ToLower(window)
	for _, m := range markupMarkers {
		if bytes.Contains(lower, m) {
			return true
		}
	}
	return false
}

func head(data []byte, n int) []byte {
	if len(data) < n {
		return data
	}
	return data[:n]
}

// SniffVisitorFile returns the content type of an upload from its bytes only:
// PNG, JPEG, GIF, WebP, AVIF, PDF, MP3, Ogg, WAV, WebM, MP4, plain text, CSV or JSON.
// SVG, ICO, BMP, HTML, XML, scripts and binaries whose first KiB carries markup
// (polyglots) answer ErrUnsupportedFileType. name only chooses between the text types:
// a ".csv" text is text/csv, a ".json" text must parse.
func SniffVisitorFile(data []byte, name string) (string, error) {
	if len(data) == 0 {
		return "", ErrEmptyVisitorFile
	}
	if ct, ok := sniffBinary(data); ok {
		if containsMarkup(head(data, sniffMarkupWindow)) {
			return "", ErrUnsupportedFileType
		}
		return ct, nil
	}
	return sniffText(data, strings.ToLower(fileExt(name)))
}

func sniffBinary(data []byte) (string, bool) {
	switch {
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png", true
	case bytes.HasPrefix(data, []byte{0xFF, 0xD8, 0xFF}):
		return "image/jpeg", true
	case bytes.HasPrefix(data, []byte("GIF87a")), bytes.HasPrefix(data, []byte("GIF89a")):
		return "image/gif", true
	case riff(data, "WEBP"):
		return "image/webp", true
	case riff(data, "WAVE"):
		return "audio/wav", true
	case bytes.HasPrefix(data, []byte("%PDF-")):
		return "application/pdf", true
	case bytes.HasPrefix(data, []byte("ID3")), mpegAudioFrame(data):
		return "audio/mpeg", true
	case bytes.HasPrefix(data, []byte("OggS")):
		if bytes.Contains(head(data, sniffCodecWindow), []byte("\x80theora")) {
			return "video/ogg", true
		}
		return "audio/ogg", true
	case bytes.HasPrefix(data, []byte{0x1A, 0x45, 0xDF, 0xA3}):
		return sniffWebM(data)
	}
	return sniffISOBMFF(data)
}

func riff(data []byte, form string) bool {
	return len(data) >= 12 && bytes.HasPrefix(data, []byte("RIFF")) && string(data[8:12]) == form
}

func mpegAudioFrame(data []byte) bool {
	if len(data) < 4 || data[0] != 0xFF || data[1]&0xE0 != 0xE0 {
		return false
	}
	version, layer := (data[1]>>3)&0x03, (data[1]>>1)&0x03
	bitrate, rate := data[2]>>4, (data[2]>>2)&0x03
	return version != 0x01 && layer != 0x00 && bitrate != 0x0F && bitrate != 0x00 && rate != 0x03
}

func sniffWebM(data []byte) (string, bool) {
	window := head(data, sniffCodecWindow)
	if !bytes.Contains(window, []byte("webm")) {
		return "", false
	}
	for _, v := range []string{"V_VP8", "V_VP9", "V_AV1", "V_MPEG4", "V_MPEGH"} {
		if bytes.Contains(window, []byte(v)) {
			return "video/webm", true
		}
	}
	for _, a := range []string{"A_OPUS", "A_VORBIS"} {
		if bytes.Contains(window, []byte(a)) {
			return "audio/webm", true
		}
	}
	return "video/webm", true
}

var (
	avifBrands      = map[string]bool{"avif": true, "avis": true}
	audioMP4Brands  = map[string]bool{"M4A ": true, "M4B ": true, "F4A ": true}
	videoMP4Brands  = map[string]bool{"isom": true, "iso2": true, "iso4": true, "iso5": true, "iso6": true, "mp41": true, "mp42": true, "avc1": true, "M4V ": true, "dash": true, "mmp4": true, "f4v ": true}
	refusedISOBrand = map[string]bool{"qt  ": true, "heic": true, "heix": true, "mif1": true, "msf1": true, "crx ": true}
)

func sniffISOBMFF(data []byte) (string, bool) {
	if len(data) < 16 || string(data[4:8]) != "ftyp" {
		return "", false
	}
	size := int(data[0])<<24 | int(data[1])<<16 | int(data[2])<<8 | int(data[3])
	if size < 16 || size > len(data) || size > 1024 {
		return "", false
	}
	brands := []string{string(data[8:12])}
	for i := 16; i+4 <= size; i += 4 {
		brands = append(brands, string(data[i:i+4]))
	}
	major := brands[0]
	switch {
	case avifBrands[major]:
		return "image/avif", true
	case refusedISOBrand[major]:
		return "", false
	case audioMP4Brands[major]:
		return "audio/mp4", true
	case videoMP4Brands[major]:
		return "video/mp4", true
	}
	for _, b := range brands[1:] {
		if avifBrands[b] {
			return "image/avif", true
		}
	}
	return "", false
}

func sniffText(data []byte, ext string) (string, error) {
	text := bytes.TrimPrefix(data, []byte("\xEF\xBB\xBF"))
	if !utf8.Valid(text) {
		return "", ErrUnsupportedFileType
	}
	for _, r := range string(text) {
		if (r < 0x20 && r != '\t' && r != '\n' && r != '\r' && r != '\f') || r == 0x7F {
			return "", ErrUnsupportedFileType
		}
	}
	trimmed := bytes.TrimSpace(text)
	if len(trimmed) == 0 || bytes.HasPrefix(trimmed, []byte("<")) || bytes.HasPrefix(trimmed, []byte("#!")) ||
		containsMarkup(text) {
		return "", ErrUnsupportedFileType
	}
	detected := http.DetectContentType(data)
	if !strings.HasPrefix(detected, "text/plain") {
		return "", ErrUnsupportedFileType
	}
	jsonLike := trimmed[0] == '{' || trimmed[0] == '['
	switch {
	case ext == ".json":
		if !jsonLike || !json.Valid(trimmed) {
			return "", ErrUnsupportedFileType
		}
		return "application/json", nil
	case ext == ".csv":
		return "text/csv; charset=utf-8", nil
	case jsonLike && json.Valid(trimmed):
		return "application/json", nil
	}
	return "text/plain; charset=utf-8", nil
}

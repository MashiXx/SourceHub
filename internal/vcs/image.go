package vcs

import (
	"encoding/base64"
	"path"
	"strings"
)

// MaxImageBytes is the largest image side (per side) a FileDiff embeds as a data URL.
const MaxImageBytes = 10 << 20

// MIMESVG is the MIME type of SVG images, which are also text.
const MIMESVG = "image/svg+xml"

var imageMIME = map[string]string{
	".png":  "image/png",
	".jpg":  "image/jpeg",
	".jpeg": "image/jpeg",
	".gif":  "image/gif",
	".bmp":  "image/bmp",
	".webp": "image/webp",
	".svg":  MIMESVG,
	".ico":  "image/x-icon",
}

// ImageMIME returns the image MIME type for a file path's extension, or "" when the
// file is not one of the previewable image types.
func ImageMIME(p string) string {
	return imageMIME[strings.ToLower(path.Ext(strings.ReplaceAll(p, "\\", "/")))]
}

// ImageDataURL encodes data as a base64 data URL; "" for an absent (empty) side.
func ImageDataURL(mime string, data []byte) string {
	if len(data) == 0 {
		return ""
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(data)
}

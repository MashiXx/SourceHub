package vcs

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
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

// FillImages sets d's image fields from the two sides' raw bytes. With a known key that still
// matches, the data URLs are not built (nothing large is copied or sent) and ImageUnchanged is set.
func (d *FileDiff) FillImages(mime string, oldData, newData []byte, known string) {
	h := sha256.New()
	var n [8]byte
	for i := range n { // length prefix: ("ab","c") must differ from ("a","bc")
		n[i] = byte(uint64(len(oldData)) >> (8 * i))
	}
	h.Write(n[:])
	h.Write(oldData)
	h.Write(newData)
	d.ImageKey = hex.EncodeToString(h.Sum(nil))
	if known != "" && known == d.ImageKey {
		d.ImageUnchanged = true
		return
	}
	d.OldImage = ImageDataURL(mime, oldData)
	d.NewImage = ImageDataURL(mime, newData)
}

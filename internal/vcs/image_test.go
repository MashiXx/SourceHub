package vcs

import "testing"

func TestImageMIME(t *testing.T) {
	for p, want := range map[string]string{
		"a.png": "image/png", "dir/B.JPG": "image/jpeg", "x.jpeg": "image/jpeg", "x.gif": "image/gif",
		"x.bmp": "image/bmp", "x.webp": "image/webp", "logo.svg": MIMESVG, "favicon.ico": "image/x-icon",
		"a.txt": "", "png": "", "dir.png/file": "", `win\x.png`: "image/png",
	} {
		if got := ImageMIME(p); got != want {
			t.Errorf("ImageMIME(%q) = %q, want %q", p, got, want)
		}
	}
}

func TestImageDataURL(t *testing.T) {
	if got := ImageDataURL("image/png", []byte("hi")); got != "data:image/png;base64,aGk=" {
		t.Fatal(got)
	}
	if ImageDataURL("image/png", nil) != "" {
		t.Fatal("empty side must be empty")
	}
}

package bugreports

import (
	"bytes"
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/osiobomighie/onsite/server/internal/storage/storagetest"
)

var (
	pngBytes  = append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 16)...)
	jpegBytes = append([]byte("\xff\xd8\xff\xe0"), make([]byte, 16)...)
	gifBytes  = append([]byte("GIF89a"), make([]byte, 16)...)
	webpBytes = append([]byte("RIFF\x00\x00\x00\x00WEBPVP8 "), make([]byte, 16)...)
)

func TestValidate_AcceptsEachImageType(t *testing.T) {
	cases := map[string]struct {
		image       []byte
		contentType string
		ext         string
	}{
		"png":  {pngBytes, "image/png", "png"},
		"jpeg": {jpegBytes, "image/jpeg", "jpg"},
		"gif":  {gifBytes, "image/gif", "gif"},
		"webp": {webpBytes, "image/webp", "webp"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			contentType, ext, err := validate("title", "message", c.image)
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if contentType != c.contentType || ext != c.ext {
				t.Fatalf("got (%q, %q), want (%q, %q)", contentType, ext, c.contentType, c.ext)
			}
		})
	}
}

func TestValidate_NoImageIsFine(t *testing.T) {
	contentType, ext, err := validate("title", "message", nil)
	if err != nil || contentType != "" || ext != "" {
		t.Fatalf("got (%q, %q, %v), want empty and nil", contentType, ext, err)
	}
}

func TestValidate_RejectsBadInput(t *testing.T) {
	cases := map[string]struct {
		title, message string
		image          []byte
	}{
		"blank title":     {"", "message", nil},
		"long title":      {strings.Repeat("a", MaxTitleLen+1), "message", nil},
		"blank message":   {"title", "", nil},
		"long message":    {"title", strings.Repeat("a", MaxMessageLen+1), nil},
		"not an image":    {"title", "message", []byte("<?php echo 1; ?>")},
		"empty image":     {"title", "message", []byte{}},
		"oversize image":  {"title", "message", append(bytes.Clone(pngBytes), make([]byte, MaxImageBytes)...)},
		"svg is rejected": {"title", "message", []byte("<svg xmlns='http://www.w3.org/2000/svg'></svg>")},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			_, _, err := validate(c.title, c.message, c.image)
			if !errors.Is(err, ErrInvalid) {
				t.Fatalf("got %v, want ErrInvalid", err)
			}
		})
	}
}

func TestValidate_LengthLimitsCountCharactersNotBytes(t *testing.T) {
	title := strings.Repeat("é", MaxTitleLen)
	if _, _, err := validate(title, "message", nil); err != nil {
		t.Fatalf("title of %d multi-byte characters should be valid: %v", MaxTitleLen, err)
	}
}

func TestDeleteImage_SucceedsWithCancelledContext(t *testing.T) {
	objects := map[string][]byte{"bug-reports/x.png": pngBytes}
	bucket := storagetest.NewFakeBucket(t, objects)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	deleteImage(ctx, bucket, "bug-reports/x.png")

	if len(objects) != 0 {
		t.Fatalf("object was not deleted under a cancelled context: %d left", len(objects))
	}
}

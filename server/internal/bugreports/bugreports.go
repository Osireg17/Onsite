// Package bugreports stores user-submitted bug reports: a title, a message and
// an optional screenshot kept in the private bucket.
package bugreports

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/osiobomighie/onsite/server/internal/storage"
)

const (
	MaxTitleLen   = 120
	MaxMessageLen = 5000
	MaxImageBytes = 5 << 20 // 5 MiB
)

// ErrInvalid is returned for input that fails validation.
var ErrInvalid = errors.New("bugreports: invalid report")

// imageExtensions maps the sniffed content types we accept to a file extension.
var imageExtensions = map[string]string{
	"image/png":  "png",
	"image/jpeg": "jpg",
	"image/gif":  "gif",
	"image/webp": "webp",
}

// Input is a bug report as submitted. Image is nil when none was attached.
type Input struct {
	Title   string
	Message string
	Image   []byte
}

// Create saves a bug report for userID and returns its id.
//
// The image type is sniffed from its bytes; the client's claimed type and
// filename are never trusted. If the row insert fails after the image was
// uploaded, the object is deleted (best-effort).
//
// Signals:
//   - Blank or over-long title or message, an oversize image, or an image that
//     is not png/jpeg/gif/webp → ErrInvalid, nothing uploaded.
//   - Bucket upload failure → error, no row.
//   - Insert failure → error, uploaded image rolled back.
func Create(ctx context.Context, pool *pgxpool.Pool, bucket *storage.Client, userID string, in Input) (uuid.UUID, error) {
	title := strings.TrimSpace(in.Title)
	message := strings.TrimSpace(in.Message)
	contentType, ext, err := validate(title, message, in.Image)
	if err != nil {
		return uuid.Nil, err
	}

	id := uuid.New()
	var imageKey *string
	if in.Image != nil {
		key := fmt.Sprintf("bug-reports/%s.%s", id, ext)
		if err := bucket.UploadWithContentType(ctx, key, in.Image, contentType); err != nil {
			return uuid.Nil, fmt.Errorf("bugreports: uploading image: %w", err)
		}
		imageKey = &key
	}

	_, err = pool.Exec(ctx,
		`INSERT INTO bug_reports (id, user_id, title, message, image_key) VALUES ($1, $2, $3, $4, $5)`,
		id, userID, title, message, imageKey,
	)
	if err != nil {
		if imageKey != nil {
			bucket.Delete(ctx, []string{*imageKey}) //nolint:errcheck // best-effort rollback; failures are logged inside Delete
		}
		return uuid.Nil, fmt.Errorf("bugreports: saving report: %w", err)
	}
	return id, nil
}

// validate checks the trimmed fields and image, returning the image's content
// type and extension (both empty when there is no image).
func validate(title, message string, image []byte) (contentType, ext string, err error) {
	if title == "" || utf8.RuneCountInString(title) > MaxTitleLen {
		return "", "", fmt.Errorf("%w: title must be 1-%d characters", ErrInvalid, MaxTitleLen)
	}
	if message == "" || utf8.RuneCountInString(message) > MaxMessageLen {
		return "", "", fmt.Errorf("%w: message must be 1-%d characters", ErrInvalid, MaxMessageLen)
	}
	if image == nil {
		return "", "", nil
	}
	if len(image) > MaxImageBytes {
		return "", "", fmt.Errorf("%w: image exceeds %d bytes", ErrInvalid, MaxImageBytes)
	}
	contentType = http.DetectContentType(image)
	ext, ok := imageExtensions[contentType]
	if !ok {
		return "", "", fmt.Errorf("%w: image must be png, jpeg, gif or webp", ErrInvalid)
	}
	return contentType, ext, nil
}

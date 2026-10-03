package handlers

import (
	"context"
	"errors"
	"io"

	"github.com/danielgtaylor/huma/v2"
	"github.com/google/uuid"
	"github.com/osiobomighie/onsite/server/internal/bugreports"
	"github.com/osiobomighie/onsite/server/internal/logging"
	authMiddleware "github.com/osiobomighie/onsite/server/internal/middleware"
	"go.uber.org/zap"
)

type ReportBugForm struct {
	Title   string        `form:"title" minLength:"1" maxLength:"120" doc:"Short summary of the bug."`
	Message string        `form:"message" minLength:"1" maxLength:"5000" doc:"What happened and how to reproduce it."`
	Image   huma.FormFile `form:"image" required:"false" contentType:"image/png,image/jpeg,image/gif,image/webp" doc:"Optional screenshot, up to 5 MiB."`
}

type ReportBugInput struct {
	RawBody huma.MultipartFormFiles[ReportBugForm]
}

type ReportBugResponse struct {
	ID uuid.UUID `json:"id" format:"uuid"`
}

type ReportBugOutput struct {
	Body ReportBugResponse
}

// bugReporter is the storage call the report-bug handler depends on; the
// closure captures the pool and bucket.
type bugReporter func(ctx context.Context, userID string, in bugreports.Input) (uuid.UUID, error)

func ReportBugHandler(reporter bugReporter) func(context.Context, *ReportBugInput) (*ReportBugOutput, error) {
	return func(ctx context.Context, in *ReportBugInput) (*ReportBugOutput, error) {
		userID, ok := authMiddleware.UserIDFromContext(ctx)
		if !ok {
			return nil, huma.Error401Unauthorized("unauthorized")
		}

		form := in.RawBody.Data()
		report := bugreports.Input{Title: form.Title, Message: form.Message}
		if form.Image.IsSet {
			// Read one byte past the cap so an oversize part is caught here
			// rather than relying on the declared size.
			data, err := io.ReadAll(io.LimitReader(form.Image, bugreports.MaxImageBytes+1))
			if err != nil {
				return nil, huma.Error400BadRequest("could not read image")
			}
			if len(data) > bugreports.MaxImageBytes {
				return nil, huma.Error413RequestEntityTooLarge("image must be 5 MiB or smaller")
			}
			report.Image = data
		}

		id, err := reporter(ctx, userID, report)
		if err != nil {
			if errors.Is(err, bugreports.ErrInvalid) {
				return nil, huma.Error422UnprocessableEntity(err.Error())
			}
			logging.FromContext(ctx).Error("report bug failed", zap.Error(err))
			return nil, huma.Error500InternalServerError("internal server error")
		}
		return &ReportBugOutput{Body: ReportBugResponse{ID: id}}, nil
	}
}

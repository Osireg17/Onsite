package handlers

import (
	"bytes"
	"context"
	"errors"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/osiobomighie/onsite/server/internal/bugreports"
)

var pngHeader = append([]byte("\x89PNG\r\n\x1a\n"), make([]byte, 16)...)

type bugPart struct {
	name, filename, contentType string
	data                        []byte
}

func multipartBody(t *testing.T, fields map[string]string, files ...bugPart) (string, *bytes.Buffer) {
	t.Helper()
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for k, v := range fields {
		if err := w.WriteField(k, v); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range files {
		h := textproto.MIMEHeader{}
		h.Set("Content-Disposition", `form-data; name="`+f.name+`"; filename="`+f.filename+`"`)
		h.Set("Content-Type", f.contentType)
		part, err := w.CreatePart(h)
		if err != nil {
			t.Fatal(err)
		}
		_, _ = part.Write(f.data)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	return "Content-Type: " + w.FormDataContentType(), &buf
}

type recordingReporter struct {
	calls  int
	userID string
	input  bugreports.Input
	err    error
}

func (r *recordingReporter) report(_ context.Context, userID string, in bugreports.Input) (uuid.UUID, error) {
	r.calls++
	r.userID, r.input = userID, in
	if r.err != nil {
		return uuid.Nil, r.err
	}
	return uuid.New(), nil
}

func validFields() map[string]string {
	return map[string]string{"title": "Crash on submit", "message": "It hangs."}
}

func TestReportBugHandler_201WithImage(t *testing.T) {
	rec := &recordingReporter{}
	api := newTestAPI(t, Deps{ReportBug: rec.report})

	ct, body := multipartBody(t, validFields(), bugPart{"image", "shot.png", "image/png", pngHeader})
	w := api.Post("/bug-reports", ct, body)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}
	if rec.userID != "user_123" || rec.input.Title != "Crash on submit" || !bytes.Equal(rec.input.Image, pngHeader) {
		t.Fatalf("reporter got user=%q input=%+v", rec.userID, rec.input)
	}
}

func TestReportBugHandler_201WithoutImage(t *testing.T) {
	rec := &recordingReporter{}
	api := newTestAPI(t, Deps{ReportBug: rec.report})

	ct, body := multipartBody(t, validFields())
	w := api.Post("/bug-reports", ct, body)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}
	if rec.input.Image != nil {
		t.Fatalf("expected nil image, got %d bytes", len(rec.input.Image))
	}
}

func TestReportBugHandler_RejectsBadInput(t *testing.T) {
	cases := map[string]struct {
		fields map[string]string
		files  []bugPart
	}{
		"missing title":       {map[string]string{"message": "m"}, nil},
		"blank title":         {map[string]string{"title": "", "message": "m"}, nil},
		"missing message":     {map[string]string{"title": "t"}, nil},
		"title too long":      {map[string]string{"title": strings.Repeat("a", 121), "message": "m"}, nil},
		"wrong declared type": {validFields(), []bugPart{{"image", "x.pdf", "application/pdf", []byte("%PDF-1.4")}}},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			rec := &recordingReporter{}
			api := newTestAPI(t, Deps{ReportBug: rec.report})

			ct, body := multipartBody(t, c.fields, c.files...)
			w := api.Post("/bug-reports", ct, body)

			if w.Code != http.StatusUnprocessableEntity && w.Code != http.StatusBadRequest {
				t.Fatalf("expected 4xx validation error, got %d: %s", w.Code, w.Body.String())
			}
			if rec.calls != 0 {
				t.Fatal("reporter must not run for invalid input")
			}
		})
	}
}

func TestReportBugHandler_422WhenSniffedTypeIsNotAnImage(t *testing.T) {
	rec := &recordingReporter{err: bugreports.ErrInvalid}
	api := newTestAPI(t, Deps{ReportBug: rec.report})

	// Declares image/png but the bytes are not one.
	ct, body := multipartBody(t, validFields(), bugPart{"image", "x.png", "image/png", []byte("<?php ?>")})
	w := api.Post("/bug-reports", ct, body)

	if w.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422, got %d: %s", w.Code, w.Body.String())
	}
}

func TestReportBugHandler_500OnStorageFailure(t *testing.T) {
	rec := &recordingReporter{err: errors.New("db down")}
	api := newTestAPI(t, Deps{ReportBug: rec.report})

	ct, body := multipartBody(t, validFields())
	w := api.Post("/bug-reports", ct, body)

	if w.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500, got %d", w.Code)
	}
	if strings.Contains(w.Body.String(), "db down") {
		t.Error("internal error detail must not leak to the client")
	}
}

func TestReportBugHandler_413WhenDeclaredLengthOverCap(t *testing.T) {
	rec := &recordingReporter{}
	api := newTestAPI(t, Deps{ReportBug: rec.report})

	big := append(bytes.Clone(pngHeader), make([]byte, maxBugReportBodyBytes)...)
	ct, body := multipartBody(t, validFields(), bugPart{"image", "big.png", "image/png", big})
	w := api.Post("/bug-reports", ct, body)

	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413, got %d", w.Code)
	}
	if rec.calls != 0 {
		t.Fatal("reporter must not run for an oversize body")
	}
}

func TestReportBugHandler_413WhenImageIsOneByteOverCap(t *testing.T) {
	rec := &recordingReporter{}
	api := newTestAPI(t, Deps{ReportBug: rec.report})

	// Within the body cap (it has headroom for the text fields), so only the
	// handler's own image check can reject it.
	image := append(bytes.Clone(pngHeader), make([]byte, bugreports.MaxImageBytes+1-len(pngHeader))...)
	ct, body := multipartBody(t, validFields(), bugPart{"image", "big.png", "image/png", image})
	w := api.Post("/bug-reports", ct, body)

	if w.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("expected 413, got %d: %s", w.Code, w.Body.String())
	}
	if rec.calls != 0 {
		t.Fatal("reporter must not run for an oversize image")
	}
}

func TestReportBugHandler_AcceptsImageExactlyAtCap(t *testing.T) {
	rec := &recordingReporter{}
	api := newTestAPI(t, Deps{ReportBug: rec.report})

	image := append(bytes.Clone(pngHeader), make([]byte, bugreports.MaxImageBytes-len(pngHeader))...)
	ct, body := multipartBody(t, validFields(), bugPart{"image", "max.png", "image/png", image})
	w := api.Post("/bug-reports", ct, body)

	if w.Code != http.StatusCreated {
		t.Fatalf("expected 201, got %d: %s", w.Code, w.Body.String())
	}
}

func TestReportBugOperation_ContractMatchesBehaviour(t *testing.T) {
	api := newTestAPI(t, Deps{})
	op := operations(api)["POST /bug-reports"]

	if op.RequestBody == nil || !op.RequestBody.Required {
		t.Error("the multipart request body must be documented as required")
	}
	// Every status the handler can emit must be documented.
	for _, code := range []string{"400", "401", "413", "422", "429"} {
		if op.Responses[code] == nil {
			t.Errorf("response %s is not documented", code)
		}
	}
}

func TestReportBugHandler_RejectsOversizeBodyWithUnknownLength(t *testing.T) {
	rec := &recordingReporter{}
	api := newTestAPI(t, Deps{ReportBug: rec.report})

	big := append(bytes.Clone(pngHeader), make([]byte, maxBugReportBodyBytes)...)
	ct, body := multipartBody(t, validFields(), bugPart{"image", "big.png", "image/png", big})
	// Hiding the reader's type leaves Content-Length unset, as with chunked uploads.
	w := api.Post("/bug-reports", ct, io.NopCloser(body))

	if w.Code < 400 || w.Code >= 500 {
		t.Fatalf("expected a 4xx rejection, got %d", w.Code)
	}
	if rec.calls != 0 {
		t.Fatal("reporter must not run for an oversize body")
	}
}

func TestReportBugHandler_429AfterBudget(t *testing.T) {
	rec := &recordingReporter{}
	api := newTestAPI(t, Deps{ReportBug: rec.report})

	var created, limited int
	for range bugReportsPerWindow + 5 {
		ct, body := multipartBody(t, validFields())
		switch w := api.Post("/bug-reports", ct, body); w.Code {
		case http.StatusCreated:
			created++
		case http.StatusTooManyRequests:
			limited++
		default:
			t.Fatalf("unexpected status %d: %s", w.Code, w.Body.String())
		}
	}
	if created != bugReportsPerWindow || limited != 5 {
		t.Fatalf("created=%d limited=%d, want %d and 5", created, limited, bugReportsPerWindow)
	}
}

func TestReportBugHandler_401WithoutClaims(t *testing.T) {
	rec := &recordingReporter{}
	api := newTestAPIWithAuth(t, Deps{ReportBug: rec.report}, noClaimsAuth)

	ct, body := multipartBody(t, validFields())
	w := api.Post("/bug-reports", ct, body)

	if w.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401, got %d", w.Code)
	}
}

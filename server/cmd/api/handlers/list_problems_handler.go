package handlers

import (
	"context"

	"github.com/danielgtaylor/huma/v2"
	"github.com/osiobomighie/onsite/server/internal/generation"
	"github.com/osiobomighie/onsite/server/internal/logging"
	authMiddleware "github.com/osiobomighie/onsite/server/internal/middleware"
	"github.com/osiobomighie/onsite/server/internal/problems"
	"go.uber.org/zap"
)

type difficultyParam string

func (difficultyParam) Schema(huma.Registry) *huma.Schema {
	s := &huma.Schema{Type: huma.TypeString, Description: "Only return problems of this difficulty."}
	for _, d := range generation.Difficulties() {
		s.Enum = append(s.Enum, string(d))
	}
	return s
}

type domainParam string

func (domainParam) Schema(huma.Registry) *huma.Schema {
	s := &huma.Schema{Type: huma.TypeString, Description: "Only return problems in this domain."}
	for _, d := range generation.Domains() {
		s.Enum = append(s.Enum, string(d))
	}
	return s
}

// problemLister is the repository call the handler depends on. Using a
// function type rather than the pool directly keeps the handler testable
// without a live database.
type problemLister func(ctx context.Context, params problems.ListParams) ([]problems.Problem, int, error)

type ListProblemsInput struct {
	Difficulty difficultyParam `query:"difficulty"`
	Domain     domainParam     `query:"domain"`
	Limit      int             `query:"limit" default:"20" minimum:"1" maximum:"100" doc:"Page size."`
	Offset     int             `query:"offset" default:"0" minimum:"0" doc:"Number of problems to skip."`
}

type ListProblemsResponse struct {
	Data   []problems.Problem `json:"data" nullable:"false"`
	Total  int                `json:"total" doc:"Total problems matching the filters, across all pages."`
	Limit  int                `json:"limit"`
	Offset int                `json:"offset"`
}

type ListProblemsOutput struct {
	Body ListProblemsResponse
}

func ListProblemsHandler(lister problemLister) func(context.Context, *ListProblemsInput) (*ListProblemsOutput, error) {
	return func(ctx context.Context, in *ListProblemsInput) (*ListProblemsOutput, error) {
		userID, ok := authMiddleware.UserIDFromContext(ctx)
		if !ok {
			return nil, huma.Error401Unauthorized("unauthorized")
		}
		params := problems.ListParams{Limit: in.Limit, Offset: in.Offset, UserID: userID}
		if in.Difficulty != "" {
			d := string(in.Difficulty)
			params.Difficulty = &d
		}
		if in.Domain != "" {
			d := string(in.Domain)
			params.Domain = &d
		}

		probs, total, err := lister(ctx, params)
		if err != nil {
			logging.FromContext(ctx).Error("list problems failed", zap.Error(err))
			return nil, huma.Error500InternalServerError("internal server error")
		}
		if probs == nil {
			probs = []problems.Problem{}
		}

		return &ListProblemsOutput{Body: ListProblemsResponse{
			Data:   probs,
			Total:  total,
			Limit:  params.Limit,
			Offset: params.Offset,
		}}, nil
	}
}

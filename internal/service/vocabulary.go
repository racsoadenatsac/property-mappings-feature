package service

import (
	"context"
	"time"

	"iqnect.ai/api/internal/model"
	"iqnect.ai/api/internal/service/dto"

	"github.com/google/uuid"
	"iqnect.ai/api/internal"
	"iqnect.ai/api/internal/authz"
	"iqnect.ai/api/internal/mergeutil"
	"iqnect.ai/api/internal/repository"
)

type VocabularyService struct {
	repo repository.EntitiesRepository
}

func NewVocabularyService(repo repository.EntitiesRepository) *VocabularyService {
	return &VocabularyService{
		repo: repo,
	}
}

func (s *VocabularyService) AddVocabularyTerms(ctx context.Context, r *dto.AddVocabularyTermsRequest) dto.ProblemError {
	logger := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	// Make sure the user has the appropriate permissions
	// Note that no entity id is passed in, as this is a collection-level permission
	if err := principal.AssertCanDoAction(authz.EntityCreate, authz.Entity{
		Type:     authz.VocabularyTermEntity,
		TenantID: principal.TenantID,
	}, logger); err != nil {
		return dto.Error404NotFound("vocabulary not found")
	}

	// create the terms
	now := time.Now()
	ddts := make([]model.VocabularyTerm, 0, len(r.Terms))
	for _, t := range r.Terms {
		ddts = append(ddts, model.VocabularyTerm{
			ID:         uuid.New(),
			TenantID:   principal.TenantID,
			Term:       t.Term,
			Definition: t.Definition,
			CreatedBy:  model.UserReference{ID: principal.UserID},
			CreatedOn:  now,
			ModifiedBy: model.UserReference{ID: principal.UserID},
			ModifiedOn: now,
		})
	}

	// add to the database
	if err := s.repo.CreateTerms(ctx, ddts); err != nil {
		logger.Error("error creating vocabulary terms", "error", err)
		return dto.Error500InternalServerError(dto.ErrorDatabaseType, "error creating vocabulary terms", err)
	}

	return nil
}

const (
	DefaultLimit  = 1000
	DefaultOffset = 0
)

func (s *VocabularyService) GetVocabularyTerms(ctx context.Context, r *dto.GetVocabularyTermsRequest) (*dto.GetVocabularyTermsResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	// Make sure the user has the appropriate permissions
	// Note that no entity id is passed in, as this is a collection-level permission
	if err := principal.AssertCanDoAction(authz.EntityRead, authz.Entity{
		Type:     authz.VocabularyTermEntity,
		TenantID: principal.TenantID,
	}, logger); err != nil {
		return nil, dto.Error404NotFound("vocabulary not found")
	}

	limit := DefaultLimit
	if r.Limit != nil {
		limit = *r.Limit
	}
	offset := DefaultOffset
	if r.Offset != nil {
		offset = *r.Offset
	}

	terms, err := s.repo.GetAllTerms(ctx, principal.TenantID, limit, offset)
	if err != nil {
		logger.Error("error getting vocabulary terms", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "error creating vocabulary terms", err)
	}

	resp := &dto.GetVocabularyTermsResponse{}
	resp.Terms = make([]dto.VocabularyTerm, len(terms))

	for i, t := range terms {
		resp.Terms[i] = dto.VocabularyTerm{
			ID:         t.ID,
			TenantID:   t.TenantID,
			Term:       t.Term,
			Definition: t.Definition,
			CreatedBy:  t.CreatedBy,
			CreatedOn:  t.CreatedOn,
			ModifiedBy: t.ModifiedBy,
			ModifiedOn: t.ModifiedOn,
		}
	}

	return resp, nil
}

func (s *VocabularyService) UpdateVocabularyTerm(ctx context.Context, r *dto.UpdateVocabularyTermRequest) dto.ProblemError {
	logger := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	// Make sure the user has the appropriate permissions
	// Note that no entity id is passed in, as this is a collection-level permission
	if err := principal.AssertCanDoAction(authz.EntityUpdate, authz.Entity{
		Type:     authz.VocabularyTermEntity,
		TenantID: principal.TenantID,
	}, logger); err != nil {
		return dto.Error404NotFound("vocabulary not found")
	}

	// get the existing term
	t, err := s.repo.GetTerm(ctx, r.ID)
	if err != nil {
		logger.Error("error getting vocabulary term", "error", err)
		return dto.Error500InternalServerError(dto.ErrorDatabaseType, "error getting vocabulary term", err)
	}

	if err := mergeutil.ApplyPatch(t, r); err != nil {
		logger.Error("error applying vocabulary term patch", "error", err)
		return dto.Error500InternalServerError(dto.ErrorParserType, "error updating vocabulary terms", err)
	}
	t.ModifiedBy = model.UserReference{ID: principal.UserID}
	t.ModifiedOn = time.Now()

	// update the database
	if err := s.repo.UpdateTerm(ctx, t); err != nil {
		logger.Error("error updating vocabulary term", "error", err)
		return dto.Error500InternalServerError(dto.ErrorDatabaseType, "error updating vocabulary terms", err)
	}

	return nil
}

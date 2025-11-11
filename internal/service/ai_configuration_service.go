package service

import (
	"context"
	"errors"
	"time"

	"iqnect.ai/api/internal/constants"

	"github.com/google/uuid"
	"iqnect.ai/api/internal"
	"iqnect.ai/api/internal/authz"
	"iqnect.ai/api/internal/mergeutil"
	"iqnect.ai/api/internal/model"
	"iqnect.ai/api/internal/repository"
	"iqnect.ai/api/internal/service/dto"
)

// AIConfigurationService provides operations for managing AI configuration
type AIConfigurationService struct {
	repo repository.EntitiesRepository
}

// NewAIConfigurationService creates a new AIConfigurationService instance
func NewAIConfigurationService(repo repository.EntitiesRepository) *AIConfigurationService {
	return &AIConfigurationService{
		repo: repo,
	}
}

// ListPromptTemplates retrieves all AI prompt templates for the tenant of the current user.
func (s *AIConfigurationService) ListPromptTemplates(ctx context.Context) ([]*dto.AIPromptTemplateResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	templates, err := s.repo.GetTemplatesForTenant(ctx, principal.TenantID)
	if err != nil {
		logger.Error("failed to retrieve AI prompt templates", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to retrieve AI prompt templates", err)
	}

	result := make([]*dto.AIPromptTemplateResponse, 0, len(templates))
	for i, template := range templates {
		// Check if user has permission to read this template
		if err := principal.AssertCanDoAction(authz.EntityRead, authz.Entity{
			ID:       template.ID.String(),
			Type:     authz.AIPromptTemplateEntity,
			TenantID: template.TenantID,
		}, logger); err != nil {
			continue
		}

		result = append(result, dto.FromAIPromptTemplateModel(&templates[i]))
	}
	return result, nil
}

// GetPromptTemplate retrieves an AI prompt template by its ID.
func (s *AIConfigurationService) GetPromptTemplate(ctx context.Context, templateID uuid.UUID) (*dto.AIPromptTemplateResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	logger.Info("retrieved AI prompt template", "template_id", templateID.String(), "tenant_id", principal.TenantID)

	template, err := s.repo.GetPromptTemplate(ctx, templateID)
	if err != nil {
		if errors.Is(err, repository.ErrNotExist) {
			return nil, dto.Error404NotFound("AI prompt template not found")
		}
		logger.Error("failed to retrieve AI prompt template", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to retrieve AI prompt template", err)
	}

	// Validate that the user has permissions to read the template
	if err := principal.AssertCanDoAction(authz.EntityRead, authz.Entity{
		ID:       template.ID.String(),
		Type:     authz.AIPromptTemplateEntity,
		TenantID: template.TenantID,
	}, logger); err != nil {
		return nil, dto.Error403Forbidden("Permission denied")
	}

	return dto.FromAIPromptTemplateModel(template), nil
}

// CreatePromptTemplate creates a new AI prompt template.
func (s *AIConfigurationService) CreatePromptTemplate(ctx context.Context, req *dto.AIPromptTemplateCreateRequest) (*dto.AIPromptTemplateResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	// Validate that the user has permissions to create AI prompt templates
	if err := principal.AssertCanDoAction(authz.EntityCreate, authz.Entity{
		Type:     authz.AIPromptTemplateEntity,
		TenantID: principal.TenantID,
	}, logger); err != nil {
		return nil, dto.Error403Forbidden("Permission denied")
	}

	var providerID *uuid.UUID
	if req.AIProviderID != nil {
		provider, err := s.repo.GetAIProvider(ctx, principal.TenantID, *req.AIProviderID)
		if err != nil {
			if errors.Is(err, repository.ErrNotExist) {
				return nil, dto.Error404NotFound("AI provider not found")
			}
			logger.Error("failed to retrieve AI provider", "error", err)
			return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to retrieve AI provider", err)
		}

		if err := principal.AssertCanDoAction(authz.EntityRead, authz.Entity{
			ID:       provider.ID.String(),
			Type:     authz.AIProviderEntity,
			TenantID: provider.TenantID,
		}, logger); err != nil {
			return nil, dto.Error403Forbidden("Permission denied")
		}

		providerUUID := provider.ID
		providerID = &providerUUID
	}

	template := &model.AIPromptTemplate{
		ID:             uuid.New(),
		TenantID:       principal.TenantID,
		AIProviderID:   providerID,
		Type:           req.Type,
		SystemPrompt:   req.SystemPrompt,
		AppliesTo:      req.AppliesTo,
		ModelConfig:    req.ModelConfig,
		IncludedFields: req.IncludedFields,
		CreatedOn:      time.Now(),
		ModifiedOn:     time.Now(),
		CreatedBy:      model.UserReference{ID: principal.UserID},
		ModifiedBy:     model.UserReference{ID: principal.UserID},
	}

	err := s.repo.WithinTransaction(ctx, func(tranContext context.Context) error {
		if err := s.repo.CreatePromptTemplate(tranContext, template); err != nil {
			logger.Error("failed to create AI prompt template", "error", err)
			return dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to create AI prompt template", err)
		}

		// Now grant the user that just created the entity the required permissions to manage it.
		authActions, err := s.repo.CreateAndGetAuthorizedActions(tranContext, model.NewManageAuthorizedActionCreateDTO(
			template.TenantID.String(), principal.UserID, authz.AIPromptTemplateEntity, template.ID.String()))
		if err != nil {
			logger.Error("Failed to create entity authorized action", "error", err)
			return dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to create entity authorized action", err)
		}
		// Refresh the principal authorized actions, as the user now has the required permissions to manage the entity.
		principal.UpdateAuthorizedActions(authActions)
		return nil
	})
	if err != nil {
		// if the error is a StatusError, it means that the transaction has already been rolled back.
		var problemError dto.ProblemError
		if errors.As(err, &problemError) {
			return nil, problemError
		} else {
			return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to create entity", err)
		}
	}

	return s.GetPromptTemplate(ctx, template.ID)
}

// UpdatePromptTemplate updates an existing AI prompt template.
func (s *AIConfigurationService) UpdatePromptTemplate(ctx context.Context, templateID uuid.UUID, req *dto.AIPromptTemplateUpdateRequest) (*dto.AIPromptTemplateResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	template, err := s.repo.GetPromptTemplate(ctx, templateID)
	if err != nil {
		if errors.Is(err, repository.ErrNotExist) {
			return nil, dto.Error404NotFound("AI prompt template not found")
		}
		logger.Error("failed to retrieve AI prompt template", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to retrieve AI prompt template", err)
	}

	// Validate that the user has permissions to update the template
	if err := principal.AssertCanDoAction(authz.EntityUpdate, authz.Entity{
		ID:       template.ID.String(),
		Type:     authz.AIPromptTemplateEntity,
		TenantID: template.TenantID,
	}, logger); err != nil {
		return nil, dto.Error403Forbidden("Permission denied")
	}

	if err := mergeutil.ApplyPatch(template, req); err != nil {
		logger.Error("failed to apply prompt template patch", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorParserType, "failed to update AI prompt template", err)
	}
	if req.AIProviderID != nil {
		provider, err := s.repo.GetAIProvider(ctx, principal.TenantID, *req.AIProviderID)
		if err != nil {
			if errors.Is(err, repository.ErrNotExist) {
				return nil, dto.Error404NotFound("AI provider not found")
			}
			logger.Error("failed to retrieve AI provider", "error", err)
			return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to retrieve AI provider", err)
		}

		if err := principal.AssertCanDoAction(authz.EntityRead, authz.Entity{
			ID:       provider.ID.String(),
			Type:     authz.AIProviderEntity,
			TenantID: provider.TenantID,
		}, logger); err != nil {
			return nil, dto.Error403Forbidden("Permission denied")
		}

		providerUUID := provider.ID
		template.AIProviderID = &providerUUID
	}
	template.ModifiedOn = time.Now()
	template.ModifiedBy = model.UserReference{ID: principal.UserID}

	if err := s.repo.UpdatePromptTemplate(ctx, template); err != nil {
		logger.Error("failed to update AI prompt template", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to update AI prompt template", err)
	}

	return s.GetPromptTemplate(ctx, templateID)
}

// DeletePromptTemplate deletes an AI prompt template by its ID.
func (s *AIConfigurationService) DeletePromptTemplate(ctx context.Context, templateID uuid.UUID) dto.ProblemError {
	logger := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	template, err := s.repo.GetPromptTemplate(ctx, templateID)
	if err != nil {
		if errors.Is(err, repository.ErrNotExist) {
			return dto.Error404NotFound("AI prompt template not found")
		}
		logger.Error("failed to retrieve AI prompt template", "error", err)
		return dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to retrieve AI prompt template", err)
	}

	// Validate that the user has permissions to delete the template
	if err := principal.AssertCanDoAction(authz.EntityDelete, authz.Entity{
		ID:       template.ID.String(),
		Type:     authz.AIPromptTemplateEntity,
		TenantID: template.TenantID,
	}, logger); err != nil {
		return dto.Error403Forbidden("Permission denied")
	}

	if err := s.repo.DeletePromptTemplate(ctx, templateID); err != nil {
		logger.Error("failed to delete AI prompt template", "error", err)
		return dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to delete AI prompt template", err)
	}

	return nil
}

// GetTemplateForType gets the AI prompt template that should be used for the provided item type, inside the current tenant.
func (s *AIConfigurationService) GetTemplateForType(ctx context.Context, templateType model.AIPromptTemplateType, appliesTo model.AppliesTo) (*dto.AIPromptTemplateResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	template, err := s.repo.GetTemplateForType(ctx, templateType, principal.TenantID, appliesTo)
	if err != nil {
		if errors.Is(err, repository.ErrNotExist) {
			return nil, dto.Error404NotFound("AI prompt template not found for the specified type and criteria")
		}
		logger.Error("failed to retrieve AI prompt template for type", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to retrieve AI prompt template for type", err)
	}

	// Validate that the user has permissions to read the template
	if err := principal.AssertCanDoAction(authz.EntityRead, authz.Entity{
		ID:       template.ID.String(),
		Type:     authz.AIPromptTemplateEntity,
		TenantID: template.TenantID,
	}, logger); err != nil {
		return nil, dto.Error403Forbidden("Permission denied")
	}

	return dto.FromAIPromptTemplateModel(template), nil
}

// CreateSnippet creates a new AI snippet.
func (s *AIConfigurationService) CreateSnippet(ctx context.Context, req *dto.AISnippetCreateRequest) (*dto.AISnippetResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	// Validate that the user has permissions to create AI snippets
	if err := principal.AssertCanDoAction(authz.EntityCreate, authz.Entity{
		Type:     authz.AISnippetEntity,
		TenantID: principal.TenantID,
	}, logger); err != nil {
		return nil, dto.Error403Forbidden("Permission denied")
	}

	snippet := &model.AISnippet{
		ID:          uuid.New(),
		TenantID:    principal.TenantID,
		Name:        req.Name,
		Description: req.Description,
		Content:     req.Content,
		CreatedOn:   time.Now(),
		ModifiedOn:  time.Now(),
		CreatedBy:   model.UserReference{ID: principal.UserID},
	}

	err := s.repo.WithinTransaction(ctx, func(tranContext context.Context) error {
		if err := s.repo.CreateSnippet(tranContext, snippet); err != nil {
			logger.Error("failed to create AI snippet", "error", err)
			return dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to create AI snippet", err)
		}

		// Now grant the user that just created the entity the required permissions to manage it.
		authActions, err := s.repo.CreateAndGetAuthorizedActions(tranContext, model.NewManageAuthorizedActionCreateDTO(
			snippet.TenantID.String(), principal.UserID, authz.AISnippetEntity, snippet.ID.String()))
		if err != nil {
			logger.Error("Failed to create entity authorized action", "error", err)
			return dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to create entity authorized action", err)
		}
		// Refresh the principal authorized actions, as the user now has the required permissions to manage the entity.
		principal.UpdateAuthorizedActions(authActions)
		return nil
	})
	if err != nil {
		// if the error is a StatusError, it means that the transaction has already been rolled back.
		var problemError dto.ProblemError
		if errors.As(err, &problemError) {
			return nil, problemError
		} else {
			return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to create entity", err)
		}
	}

	// Retrieve the created snippet to return
	return s.GetSnippet(ctx, snippet.ID)
}

// GetSnippets retrieves all AI snippets for the tenant of the current user.
func (s *AIConfigurationService) GetSnippets(ctx context.Context) ([]*dto.AISnippetResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	snippets, err := s.repo.GetSnippetsForTenant(ctx, principal.TenantID)
	if err != nil {
		logger.Error("failed to retrieve AI snippets", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to retrieve AI snippets", err)
	}

	result := make([]*dto.AISnippetResponse, 0, len(snippets))
	for i, snippet := range snippets {
		// Check if user has permission to read this snippet
		if err := principal.AssertCanDoAction(authz.EntityRead, authz.Entity{
			ID:       snippet.ID.String(),
			Type:     authz.AISnippetEntity,
			TenantID: snippet.TenantID,
		}, logger); err != nil {
			continue
		}

		result = append(result, dto.FromAISnippetModel(&snippets[i]))
	}
	if principal.TenantID != constants.SystemTenantID {
		// Now, get the snippets on the system tenant. They will always be readable by the user, so don't even do permission checks on them.
		systemSnippets, err := s.repo.GetSnippetsForTenant(ctx, constants.SystemTenantID)
		if err != nil {
			logger.Error("failed to retrieve system AI snippets", "error", err)
			return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to retrieve system AI snippets", err)
		}
		for i := range systemSnippets {
			result = append(result, dto.FromAISnippetModel(&systemSnippets[i]))
		}
	}
	return result, nil
}

// GetSnippet retrieves an AI snippet by its ID.
func (s *AIConfigurationService) GetSnippet(ctx context.Context, snippetID uuid.UUID) (*dto.AISnippetResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	snippet, err := s.repo.GetSnippet(ctx, snippetID)
	if err != nil {
		if errors.Is(err, repository.ErrNotExist) {
			return nil, dto.Error404NotFound("AI snippet not found")
		}
		logger.Error("failed to retrieve AI snippet", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to retrieve AI snippet", err)
	}

	// Validate that the user has permissions to read the snippet
	if err := principal.AssertCanDoAction(authz.EntityRead, authz.Entity{
		ID:       snippet.ID.String(),
		Type:     authz.AISnippetEntity,
		TenantID: snippet.TenantID,
	}, logger); err != nil {
		return nil, dto.Error403Forbidden("Permission denied")
	}

	return dto.FromAISnippetModel(snippet), nil
}

// UpdateSnippet updates an existing AI snippet.
func (s *AIConfigurationService) UpdateSnippet(ctx context.Context, snippetID uuid.UUID, req *dto.AISnippetUpdateRequest) (*dto.AISnippetResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	snippet, err := s.repo.GetSnippet(ctx, snippetID)
	if err != nil {
		if errors.Is(err, repository.ErrNotExist) {
			return nil, dto.Error404NotFound("AI snippet not found")
		}
		logger.Error("failed to retrieve AI snippet", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to retrieve AI snippet", err)
	}

	// Validate that the user has permissions to update the snippet
	if err := principal.AssertCanDoAction(authz.EntityUpdate, authz.Entity{
		ID:       snippet.ID.String(),
		Type:     authz.AISnippetEntity,
		TenantID: snippet.TenantID,
	}, logger); err != nil {
		return nil, dto.Error403Forbidden("Permission denied")
	}

	// Update the snippet fields
	if req.Name != "" {
		snippet.Name = req.Name
	}
	if req.Description != "" {
		snippet.Description = req.Description
	}
	if req.Content != "" {
		snippet.Content = req.Content
	}
	snippet.ModifiedOn = time.Now()
	snippet.ModifiedBy = model.UserReference{ID: principal.UserID}

	if err := s.repo.UpdateSnippet(ctx, snippet); err != nil {
		logger.Error("failed to update AI snippet", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to update AI snippet", err)
	}

	// Retrieve the updated snippet to return
	return s.GetSnippet(ctx, snippetID)
}

// DeleteSnippet deletes an AI snippet by its ID.
func (s *AIConfigurationService) DeleteSnippet(ctx context.Context, snippetID uuid.UUID) dto.ProblemError {
	logger := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	snippet, err := s.repo.GetSnippet(ctx, snippetID)
	if err != nil {
		if errors.Is(err, repository.ErrNotExist) {
			return dto.Error404NotFound("AI snippet not found")
		}
		logger.Error("failed to retrieve AI snippet", "error", err)
		return dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to retrieve AI snippet", err)
	}

	// Validate that the user has permissions to delete the snippet
	if err := principal.AssertCanDoAction(authz.EntityDelete, authz.Entity{
		ID:       snippet.ID.String(),
		Type:     authz.AISnippetEntity,
		TenantID: snippet.TenantID,
	}, logger); err != nil {
		return dto.Error403Forbidden("Permission denied")
	}

	if err := s.repo.DeleteSnippet(ctx, snippetID); err != nil {
		logger.Error("failed to delete AI snippet", "error", err)
		return dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to delete AI snippet", err)
	}

	return nil
}

// ListProviders retrieves all AI providers for the tenant of the current user.
func (s *AIConfigurationService) ListProviders(ctx context.Context) ([]*dto.AIProviderResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	providers, err := s.repo.GetAIProvidersForTenant(ctx, principal.TenantID)
	if err != nil {
		logger.Error("failed to retrieve AI providers", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to retrieve AI providers", err)
	}

	result := make([]*dto.AIProviderResponse, 0, len(providers))
	for i := range providers {
		provider := &providers[i]
		if err := principal.AssertCanDoAction(authz.EntityRead, authz.Entity{
			ID:       provider.ID.String(),
			Type:     authz.AIProviderEntity,
			TenantID: provider.TenantID,
		}, logger); err != nil {
			continue
		}

		result = append(result, dto.FromAIProviderModel(provider))
	}

	return result, nil
}

// GetProvider retrieves an AI provider by its ID.
func (s *AIConfigurationService) GetProvider(ctx context.Context, providerID uuid.UUID) (*dto.AIProviderResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	provider, err := s.repo.GetAIProvider(ctx, principal.TenantID, providerID)
	if err != nil {
		if errors.Is(err, repository.ErrNotExist) {
			return nil, dto.Error404NotFound("AI provider not found")
		}
		logger.Error("failed to retrieve AI provider", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to retrieve AI provider", err)
	}

	if err := principal.AssertCanDoAction(authz.EntityRead, authz.Entity{
		ID:       provider.ID.String(),
		Type:     authz.AIProviderEntity,
		TenantID: provider.TenantID,
	}, logger); err != nil {
		return nil, dto.Error403Forbidden("Permission denied")
	}

	return dto.FromAIProviderModel(provider), nil
}

// CreateProvider creates a new AI provider.
func (s *AIConfigurationService) CreateProvider(ctx context.Context, req *dto.AIProviderCreateRequest) (*dto.AIProviderResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	if err := principal.AssertCanDoAction(authz.EntityCreate, authz.Entity{
		Type:     authz.AIProviderEntity,
		TenantID: principal.TenantID,
	}, logger); err != nil {
		return nil, dto.Error403Forbidden("Permission denied")
	}

	provider := &model.AIProvider{
		ID:          uuid.New(),
		TenantID:    principal.TenantID,
		Name:        req.Name,
		Description: req.Description,
		Type:        req.Type,
		Config:      req.Config,
		CreatedOn:   time.Now(),
		ModifiedOn:  time.Now(),
		CreatedBy:   model.UserReference{ID: principal.UserID},
		ModifiedBy:  model.UserReference{ID: principal.UserID},
	}

	err := s.repo.WithinTransaction(ctx, func(tranContext context.Context) error {
		if err := s.repo.CreateAIProvider(tranContext, provider); err != nil {
			if errors.Is(err, repository.ErrDuplicate) {
				return dto.Error409Conflict("AI provider with the same name already exists")
			}
			logger.Error("failed to create AI provider", "error", err)
			return dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to create AI provider", err)
		}

		// Now grant the user that just created the entity the required permissions to manage it.
		authActions, err := s.repo.CreateAndGetAuthorizedActions(tranContext, model.NewManageAuthorizedActionCreateDTO(
			provider.TenantID.String(), principal.UserID, authz.AIProviderEntity, provider.ID.String()))
		if err != nil {
			logger.Error("Failed to create entity authorized action", "error", err)
			return dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to create entity authorized action", err)
		}
		// Refresh the principal authorized actions, as the user now has the required permissions to manage the entity.
		principal.UpdateAuthorizedActions(authActions)
		return nil
	})
	if err != nil {
		// if the error is a StatusError, it means that the transaction has already been rolled back.
		var problemError dto.ProblemError
		if errors.As(err, &problemError) {
			return nil, problemError
		} else {
			return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to create entity", err)
		}
	}

	return s.GetProvider(ctx, provider.ID)
}

// UpdateProvider updates an existing AI provider.
func (s *AIConfigurationService) UpdateProvider(ctx context.Context, providerID uuid.UUID, req *dto.AIProviderUpdateRequest) (*dto.AIProviderResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	provider, err := s.repo.GetAIProvider(ctx, principal.TenantID, providerID)
	if err != nil {
		if errors.Is(err, repository.ErrNotExist) {
			return nil, dto.Error404NotFound("AI provider not found")
		}
		logger.Error("failed to retrieve AI provider", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to retrieve AI provider", err)
	}

	if err := principal.AssertCanDoAction(authz.EntityUpdate, authz.Entity{
		ID:       provider.ID.String(),
		Type:     authz.AIProviderEntity,
		TenantID: provider.TenantID,
	}, logger); err != nil {
		return nil, dto.Error403Forbidden("Permission denied")
	}

	if err := mergeutil.ApplyPatch(provider, struct {
		Name        *string               `json:"name,omitempty"`
		Description *string               `json:"description,omitempty"`
		Type        *model.AIProviderType `json:"type,omitempty"`
	}{
		Name:        req.Name,
		Description: req.Description,
		Type:        req.Type,
	}); err != nil {
		logger.Error("failed to apply AI provider patch", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorParserType, "failed to update AI provider", err)
	}
	if req.Config != nil {
		err := provider.Config.Merge(req.Config)
		if err != nil {
			return nil, dto.Error500InternalServerError(dto.ErrorValidationType, "Failed to merge provider configuration", err)
		}
	}
	provider.ModifiedOn = time.Now()
	provider.ModifiedBy = model.UserReference{ID: principal.UserID}

	if err := s.repo.UpdateAIProvider(ctx, provider); err != nil {
		if errors.Is(err, repository.ErrDuplicate) {
			return nil, dto.Error409Conflict("AI provider with the same name already exists")
		}
		logger.Error("failed to update AI provider", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to update AI provider", err)
	}

	return s.GetProvider(ctx, providerID)
}

// DeleteProvider deletes an AI provider by its ID.
func (s *AIConfigurationService) DeleteProvider(ctx context.Context, providerID uuid.UUID) dto.ProblemError {
	logger := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	provider, err := s.repo.GetAIProvider(ctx, principal.TenantID, providerID)
	if err != nil {
		if errors.Is(err, repository.ErrNotExist) {
			return dto.Error404NotFound("AI provider not found")
		}
		logger.Error("failed to retrieve AI provider", "error", err)
		return dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to retrieve AI provider", err)
	}

	if err := principal.AssertCanDoAction(authz.EntityDelete, authz.Entity{
		ID:       provider.ID.String(),
		Type:     authz.AIProviderEntity,
		TenantID: provider.TenantID,
	}, logger); err != nil {
		return dto.Error403Forbidden("Permission denied")
	}

	if err := s.repo.DeleteAIProvider(ctx, principal.TenantID, providerID); err != nil {
		logger.Error("failed to delete AI provider", "error", err)
		if errors.Is(err, repository.ErrDeleteFailed) {
			return dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to delete AI provider", err)
		}
		return dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to delete AI provider", err)
	}

	return nil
}

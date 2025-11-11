package dto

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"

	"iqnect.ai/api/internal/model"
)

// AIPromptTemplateResponse represents an AI prompt template in the IQNECT system for the service layer.
type AIPromptTemplateResponse struct {
	ID             uuid.UUID                  `json:"id"`
	TenantID       uuid.UUID                  `json:"tenant_id"`
	AIProviderID   *uuid.UUID                 `json:"ai_provider_id"`
	Type           model.AIPromptTemplateType `json:"type"`
	SystemPrompt   string                     `json:"system_prompt"`
	AppliesTo      model.AppliesTo            `json:"applies_to"`
	ModelConfig    json.RawMessage            `json:"model_config,omitempty"`
	IncludedFields string                     `json:"included_fields"`
	CreatedOn      time.Time                  `json:"created_on"`
	ModifiedOn     time.Time                  `json:"modified_on"`
	CreatedBy      model.UserReference        `json:"created_by"`
	ModifiedBy     model.UserReference        `json:"modified_by"`
}

// AISnippetResponse represents an AI snippet in the IQNECT system for the service layer.
type AISnippetResponse struct {
	ID          uuid.UUID           `json:"id"`
	TenantID    uuid.UUID           `json:"tenant_id"`
	Name        string              `json:"name"`
	Description string              `json:"description"`
	Content     string              `json:"content"`
	CreatedOn   time.Time           `json:"created_on"`
	ModifiedOn  time.Time           `json:"modified_on"`
	CreatedBy   model.UserReference `json:"created_by"`
	ModifiedBy  model.UserReference `json:"modified_by"`
}

// AIPromptTemplateCreateRequest represents the payload to create an AI prompt template.
type AIPromptTemplateCreateRequest struct {
	Type           model.AIPromptTemplateType `json:"type" validate:"required,oneof=QUALITY COVERAGE DECOMPOSITION AUTOCOMPLETE EXPAND DESCRIBE_IMAGES SUMMARIZE CHANGE_TONE ADD_FORMATTING FIX_SPELLING_AND_GRAMMAR TRANSLATE ASK_ANYTHING"`
	SystemPrompt   string                     `json:"system_prompt" validate:"required"`
	AppliesTo      model.AppliesTo            `json:"applies_to"`
	ModelConfig    json.RawMessage            `json:"model_config,omitempty"`
	IncludedFields string                     `json:"included_fields" validate:"required"`
	AIProviderID   *uuid.UUID                 `json:"ai_provider_id,omitempty"`
}

// AIPromptTemplateUpdateRequest represents the payload to update an AI prompt template.
type AIPromptTemplateUpdateRequest struct {
	Type           *model.AIPromptTemplateType `json:"type,omitempty" validate:"omitempty,oneof=QUALITY COVERAGE DECOMPOSITION AUTOCOMPLETE EXPAND DESCRIBE_IMAGES SUMMARIZE CHANGE_TONE ADD_FORMATTING FIX_SPELLING_AND_GRAMMAR TRANSLATE ASK_ANYTHING"`
	SystemPrompt   *string                     `json:"system_prompt,omitempty" validate:"omitempty"`
	AppliesTo      *model.AppliesTo            `json:"applies_to,omitempty"`
	ModelConfig    *json.RawMessage            `json:"model_config,omitempty"`
	IncludedFields *string                     `json:"included_fields,omitempty" validate:"omitempty"`
	AIProviderID   *uuid.UUID                  `json:"ai_provider_id,omitempty"`
}

type AISnippetCreateRequest struct {
	Name        string `json:"name" validate:"required"`
	Description string `json:"description"`
	Content     string `json:"content" validate:"required"`
}

type AISnippetUpdateRequest struct {
	Name        string `json:"name,omitempty" validate:"omitempty"`
	Description string `json:"description,omitempty" validate:"omitempty"`
	Content     string `json:"content,omitempty" validate:"omitempty"`
}

// FromAIPromptTemplateModel converts an AIPromptTemplate model to its service equivalent.
func FromAIPromptTemplateModel(template *model.AIPromptTemplate) *AIPromptTemplateResponse {
	response := &AIPromptTemplateResponse{
		ID:             template.ID,
		TenantID:       template.TenantID,
		AIProviderID:   template.AIProviderID,
		Type:           template.Type,
		SystemPrompt:   template.SystemPrompt,
		AppliesTo:      template.AppliesTo,
		ModelConfig:    template.ModelConfig,
		IncludedFields: template.IncludedFields,
		CreatedOn:      template.CreatedOn,
		ModifiedOn:     template.ModifiedOn,
		CreatedBy:      template.CreatedBy,
		ModifiedBy:     template.ModifiedBy,
	}

	return response
}

// FromAISnippetModel converts an AISnippet model to its service equivalent.
func FromAISnippetModel(snippet *model.AISnippet) *AISnippetResponse {
	return &AISnippetResponse{
		ID:          snippet.ID,
		TenantID:    snippet.TenantID,
		Name:        snippet.Name,
		Description: snippet.Description,
		Content:     snippet.Content,
		CreatedOn:   snippet.CreatedOn,
		ModifiedOn:  snippet.ModifiedOn,
		CreatedBy:   snippet.CreatedBy,
		ModifiedBy:  snippet.ModifiedBy,
	}
}

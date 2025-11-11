package dto

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"iqnect.ai/api/internal/model"
)

// AIAsyncTaskResponse represents the response for getting an async AI task status
type AIAsyncTaskResponse struct {
	ID            uuid.UUID               `json:"id"`                        // Unique identifier for the async request
	RequestID     string                  `json:"request_id"`                // Request ID from the original request context
	Status        model.AsyncAITaskStatus `json:"status"`                    // Current status of the task
	StartedOn     *time.Time              `json:"started_on,omitempty"`      // When the task began processing
	Response      json.RawMessage         `json:"response,omitempty"`        // JSON response from the AI provider when completed
	ErrorMessage  *string                 `json:"error,omitempty"`           // Error information when the task fails
	AIModel       string                  `json:"ai_model"`                  // AI model used for the request
	Provider      string                  `json:"provider"`                  // AI provider name
	CreatedOn     time.Time               `json:"created_on"`                // When the async request was created
	LastCheckedOn *time.Time              `json:"last_checked_on,omitempty"` // When the request status was last checked
	ResolvedOn    *time.Time              `json:"resolved_on,omitempty"`     // When the request was resolved with a response
}

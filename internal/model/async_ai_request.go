package model

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

type AsyncAITaskStatus string

const (
	AsyncAITaskStatusPending    AsyncAITaskStatus = "PENDING"
	AsyncAITaskStatusInProgress AsyncAITaskStatus = "IN_PROGRESS"
	AsyncAITaskStatusCompleted  AsyncAITaskStatus = "COMPLETED"
	AsyncAITaskStatusFailed     AsyncAITaskStatus = "FAILED"
)

type AsyncAITaskType string

const (
	AsyncAnalysisTask  AsyncAITaskType = "ANALYSIS"
	AsyncDecomposeTask AsyncAITaskType = "DECOMPOSE"
	AsyncRefactorTask  AsyncAITaskType = "REFACTOR"
)

// AsyncAITask tracks asynchronous AI requests and their responses.
type AsyncAITask struct {
	ID            uuid.UUID         `db:"id" json:"id"` // Unique identifier for the async task
	TenantID      uuid.UUID         `db:"tenant_id" json:"tenant_id"`
	Type          AsyncAITaskType   `db:"type" json:"type"`                                 // Type of AI task (e.g., "text_completion", "image_generation")
	RequestID     string            `db:"request_id" json:"request_id"`                     // Request ID from the original request context
	Payload       json.RawMessage   `db:"payload" json:"payload,omitempty"`                 // Original request payload stored for async processing
	PayloadHash   string            `db:"payload_hash" json:"payload_hash"`                 // Hash of the request payload to detect duplicate tasks
	Response      json.RawMessage   `db:"response" json:"response,omitempty"`               // JSON response from the AI provider when completed
	ErrorDetail   *string           `db:"error_detail" json:"error_detail,omitempty"`       // Error information captured when the task fails
	Model         string            `db:"model" json:"model"`                               // AI model used for the task (e.g., gpt-4, gpt-3.5-turbo)
	Provider      string            `db:"provider" json:"provider"`                         // AI provider name (e.g., OpenAI, Anthropic)
	Status        AsyncAITaskStatus `db:"status" json:"status"`                             // Lifecycle status of the async task
	StartedOn     *time.Time        `db:"started_on" json:"started_on,omitempty"`           // When the task entered the IN_PROGRESS state
	CreatedOn     time.Time         `db:"created_on" json:"created_on"`                     // When the async task was created
	LastCheckedOn *time.Time        `db:"last_checked_on" json:"last_checked_on,omitempty"` // When the task status was last checked
	ResolvedOn    *time.Time        `db:"resolved_on" json:"resolved_on,omitempty"`         // When the task finished processing (success or failure)
}

// IsResolved returns true if the async task has been resolved (has a response).
func (a *AsyncAITask) IsResolved() bool {
	return a.Status == AsyncAITaskStatusCompleted || a.Status == AsyncAITaskStatusFailed || a.ResolvedOn != nil
}

// IsPending returns true if the async task is still pending (not resolved).
func (a *AsyncAITask) IsPending() bool {
	return a.Status == AsyncAITaskStatusPending && a.ResolvedOn == nil
}

// IsFailed returns true if the async task ended with a failure.
func (a *AsyncAITask) IsFailed() bool {
	return a.Status == AsyncAITaskStatusFailed
}

func (a *AsyncAITask) IsInProgress() bool {
	return a.Status == AsyncAITaskStatusInProgress
}

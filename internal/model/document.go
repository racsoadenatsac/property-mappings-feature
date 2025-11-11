package model

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
)

// DocumentTaskStatus represents the Postgres enum analytics.document_processing_task_status
type DocumentTaskStatus string

const (
	DocumentTaskStatusPending    DocumentTaskStatus = "PENDING"
	DocumentTaskStatusInProgress DocumentTaskStatus = "IN_PROGRESS"
	DocumentTaskStatusCompleted  DocumentTaskStatus = "COMPLETED"
	DocumentTaskStatusFailed     DocumentTaskStatus = "FAILED"
)

// DocumentTask maps to the document_processing_task table
type DocumentTask struct {
	ID         uuid.UUID          `db:"id" json:"id"`
	TenantID   uuid.UUID          `db:"tenant_id" json:"tenant_id"`
	CreatedOn  time.Time          `db:"created_on" json:"created_on"`
	UpdatedOn  time.Time          `db:"updated_on" json:"updated_on"`
	CreatedBy  UserReference      `db:"created_by" json:"created_by,omitempty"`
	StartedOn  *time.Time         `db:"started_on" json:"started_on,omitempty"`
	StorageKey string             `db:"storage_key" json:"storage_key"`
	FileType   string             `db:"file_type" json:"file_type"`
	TaskType   string             `db:"task_type" json:"task_type"`
	FileName   string             `db:"file_name" json:"filename"`
	Status     DocumentTaskStatus `db:"status" json:"status"`
	Errors     string             `db:"errors" json:"errors"`
	Response   json.RawMessage    `db:"response" json:"response,omitempty"`
	Arguments  json.RawMessage    `db:"arguments" json:"arguments,omitempty"`
}

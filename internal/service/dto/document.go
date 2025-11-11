package dto

import (
	"encoding/json"
	"time"

	"github.com/google/uuid"
	"iqnect.ai/api/internal/model"
)

// DocumentTaskCreateRequest represents the request payload for registering a new tasks to process documents
type DocumentTaskCreateRequest struct {
	FileStorageKey string          `json:"storage_key" validate:"required"`
	FileName       string          `json:"file_name" validate:"required,not_blank"`
	SystemID       string          `json:"system_id" validate:"required,not_blank"`
	FileType       string          `json:"file_type" validate:"required,oneof=application/pdf application/msword application/vnd.openxmlformats-officedocument.wordprocessingml.document application/vnd.openxmlformats-officedocument.presentationml.presentation application/vnd.ms-powerpoint"`
	TaskType       string          `json:"task_type" validate:"required,oneof=DOCUMENT_STRUCTURE"`
	Arguments      json.RawMessage `json:"arguments,omitempty"`
}

// DocumentTaskResponse represents the status of a document processing task
type DocumentTaskResponse struct {
	ID        uuid.UUID                `json:"id"`
	Filename  string                   `json:"filename"`
	FileType  string                   `json:"file_type"`
	TaskType  string                   `json:"task_type"`
	UpdatedOn time.Time                `json:"updated_on"`
	CreatedOn time.Time                `json:"created_on"`
	StartedOn *time.Time               `json:"started_on,omitempty"`
	Status    model.DocumentTaskStatus `json:"status"`
	Errors    string                   `json:"errors,omitempty"`
	Response  json.RawMessage          `json:"response,omitempty"`
	Arguments json.RawMessage          `json:"arguments,omitempty"`
}

type DocumentTaskQueueItem struct {
	ID   uuid.UUID `json:"task_id"`
	Type string    `json:"task_type"`
}

// --- Document Analysis DTOs ---

// Document represents the analyzed output of a PDF document, aligned with the TypeSpec.
type Document struct {
	ID                 uuid.UUID              `json:"id"`
	Filename           string                 `json:"filename"`
	Title              string                 `json:"title"`
	PageCount          int32                  `json:"page_count"`
	PrintedPageNumbers []MapIntString         `json:"printed_page_numbers"`
	Headers            []Element              `json:"headers,omitempty"`
	Footers            []Element              `json:"footers,omitempty"`
	TableOfContents    *Element               `json:"table_of_contents,omitempty"`
	Contents           []Element              `json:"contents"`
	Tables             []Table                `json:"tables,omitempty"`
	Images             []ImageReference       `json:"images,omitempty"`
	Anomalies          []Anomaly              `json:"anomalies,omitempty"`
	Errors             []string               `json:"errors,omitempty"`
	Attributes         map[string]interface{} `json:"attributes,omitempty"`
}

// Element represents a structural component of a document.
type Element struct {
	ID           string                 `json:"id"`
	Type         string                 `json:"type"`
	Text         string                 `json:"text"`
	Content      string                 `json:"content"`
	BoundingBox  BBox                   `json:"bounding_box"`
	StartingPage int32                  `json:"starting_page"`
	EndingPage   int32                  `json:"ending_page"`
	Children     []Element              `json:"children,omitempty"`
	Attributes   map[string]interface{} `json:"attributes,omitempty"`
}

// BBox represents a bounding box with coordinates.
type BBox struct {
	X      float32 `json:"x"`
	Y      float32 `json:"y"`
	Width  float32 `json:"width"`
	Height float32 `json:"height"`
}

// MapIntString is a key-value pair for mapping integer keys to string values.
type MapIntString struct {
	Key   int32  `json:"key"`
	Value string `json:"value"`
}

// Table represents a table extracted from the document.
type Table struct {
	ID          string        `json:"id"`
	Headers     []string      `json:"headers"`
	Rows        []interface{} `json:"rows"`
	Caption     string        `json:"caption"`
	Description string        `json:"description"`
	Location    BBox          `json:"location"`
}

// ImageReference represents a reference to an image within the document.
type ImageReference struct {
	Name        string `json:"name"`
	URL         string `json:"url"`
	Description string `json:"description"`
	PageNumber  int32  `json:"page_number"`
	SectionID   string `json:"section_id"`
	Paragraph   int32  `json:"paragraph"`
	Figure      Figure `json:"figure"`
	Location    BBox   `json:"location"`
}

// Figure represents a figure with its ID and caption.
type Figure struct {
	FigureID string `json:"figure_id"`
	Caption  string `json:"caption"`
}

// Anomaly represents a detected issue or irregularity in the document.
type Anomaly struct {
	Type              string `json:"type"`
	SectionID         string `json:"section_id"`
	PreviousSectionID string `json:"previous_section_id"`
	PageNumber        int32  `json:"page_number"`
	PrintedPageNumber string `json:"printed_page_number"`
	Details           string `json:"details"`
}

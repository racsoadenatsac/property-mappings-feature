package dto

import (
	"time"

	"github.com/google/uuid"
	"iqnect.ai/api/internal/model"
)

type ResourceMetricsRequest struct {
	Resources []ResourceMetricRequest `json:"resources"`
}

type ResourceMetricRequest struct {
	SystemID         uuid.UUID `json:"system_id" validate:"required"`
	SystemResourceID string    `json:"system_resource_id" validate:"required"`
}

// ResourceMetricResult is almost a 1-1 copy of the model.ResourceMetricResult, but it may change in the future so it's duplicated
type ResourceMetricResult struct {
	SystemID           uuid.UUID              `json:"system_id" validate:"required"`
	SystemResourceID   string                 `json:"system_resource_id" validate:"required"`
	SystemLastModified time.Time              `json:"system_last_modified" validate:"required"`
	Metrics            []model.AnalysisMetric `json:"metrics" validate:"required,dive"`
}

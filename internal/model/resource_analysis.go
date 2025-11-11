package model

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
)

type SystemResource struct {
	SystemID         uuid.UUID `json:"system_id"`
	SystemResourceID string    `json:"system_resource_id"`
}

func (s SystemResource) String() string {
	return fmt.Sprintf("(%s, %s)", s.SystemID, s.SystemResourceID)
}

// ResourceSnapshot stores snapshots of resources for analysis.
type ResourceSnapshot struct {
	ID                      uuid.UUID `db:"id" json:"id"`                                                 // Unique identifier for each characteristic
	TenantID                uuid.UUID `db:"tenant_id" json:"tenant_id"`                                   // Identifier of the tenant
	SystemID                uuid.UUID `db:"system_id" json:"system_id"`                                   // Identifier of the system
	SystemLastModified      time.Time `db:"system_last_modified" json:"system_last_modified"`             // Timestamp when the resource was last modified in the external system
	SystemResourceID        string    `db:"system_resource_id" json:"system_resource_id"`                 // The unique way to identify a resource within the system it is coming from
	ResourceHash            string    `db:"resource_hash" json:"resource_hash"`                           // MD5 hash of the resource, used to identify the resource at the specific point in time when the evaluation was done
	ExternalResourceShapeID uuid.UUID `db:"external_resource_shape_id" json:"external_resource_shape_id"` // Identifier of the external resource shape this resource belongs to
	CreatedOn               time.Time `db:"created_on" json:"created_on"`                                 // Timestamp when the snapshot was created
	Latest                  bool      `db:"latest" json:"latest"`                                         // Flag to indicate if this is the latest snapshot on this SystemResourceID
}

// ResourceAnalysisMetricType represents the type of the metric.
type ResourceAnalysisMetricType string

const (
	ResourceAnalysisMetricTypeQuality   ResourceAnalysisMetricType = "QUALITY"   // Quality metric for the resource
	ResourceAnalysisMetricTypeDuplicate ResourceAnalysisMetricType = "DUPLICATE" // Duplicate metric for the resource
	ResourceAnalysisMetricTypeCoverage  ResourceAnalysisMetricType = "COVERAGE"  // Coverage metric for the resource
	ResourceAnalysisMetricTypeOverall   ResourceAnalysisMetricType = "OVERALL"   // Overall metric for the resource
)

// ResourceAnalysisMetric stores metrics for resource analysis.
type ResourceAnalysisMetric struct {
	ResourceSnapshotID uuid.UUID                  `db:"resource_snapshot_id" json:"resource_snapshot_id"` // Identifier of the resource snapshot
	Type               ResourceAnalysisMetricType `db:"type" json:"type"`                                 // Type of the metric
	Value              float64                    `db:"value" json:"value"`                               // Value of the metric
	Data               json.RawMessage            `db:"data" json:"data"`                                 // Additional data for the metric, raw JSON
	CreatedOn          time.Time                  `db:"created_on" json:"created_on"`                     // Timestamp when the metric was created
}

type MetricMetadata interface {
	markerMethod()
}

// QualityMetricData represents the structure of the data field when the metric type is quality.
// It includes jsonschema_description tags to provide a description for the JSON schema, helping LLM to understand the schema.
type QualityMetricData struct {
	Feedback        []Improvement `json:"feedback" jsonschema_description:"List of domains where the resource can be improved. If there are no issues, this can be an empty array."`
	FeedbackDomains []string      `json:"feedback_domains" jsonschema_description:"Name of the domains, should be left empty by the llm"`
	Suggestion      string        `json:"suggestion" jsonschema_description:"Rewritten resource text, using the feedback to produce a better score. This should be HTML and maintain any img links in the original resource text."`
}

func (QualityMetricData) markerMethod() {}

// Improvement represents an improvement suggestion for a resource.
type Improvement struct {
	Domain     string `json:"domain" jsonschema_description:"Category of issue"`
	DomainText string `json:"text" jsonschema_description:"Contains the detailed feedback, with two lists describing what is wrong and how to fix it. Uses HTML with basic rich text, but no headings."`
}

// DuplicateMetricData represents the structure of the data field when the metric type is duplicates.
type DuplicateMetricData struct {
	Neighbors []Neighbor `json:"neighbors"` // Array of resource URIs and distances
}

func (DuplicateMetricData) markerMethod() {}

// Neighbor represents a nearby resource in the duplicate analysis.
type Neighbor struct {
	SystemID         uuid.UUID `json:"system_id"`
	SystemResourceID string    `json:"system_resource_id"` // the id of the neighbour in the system
	Distance         float64   `json:"distance"`           // the similarity score
}

// CoverageMetricData represents the structure of the data field when the metric type is coverage.
type CoverageMetricData struct {
	Text string `json:"text" jsonschema_description:"Description of the coverage issues"`
}

func (CoverageMetricData) markerMethod() {}

// OverallMetricData represents an empty struct for the overall metric type
type OverallMetricData struct {
}

func (OverallMetricData) markerMethod() {}

// GetData unmarshals the Data field into the appropriate struct based on the metric type.
func (m *ResourceAnalysisMetric) GetData() (MetricMetadata, error) {
	switch m.Type {
	case ResourceAnalysisMetricTypeQuality:
		var data QualityMetricData
		if err := json.Unmarshal(m.Data, &data); err != nil {
			return nil, err
		}
		return data, nil
	case ResourceAnalysisMetricTypeDuplicate:
		var data DuplicateMetricData
		if err := json.Unmarshal(m.Data, &data); err != nil {
			return nil, err
		}
		return data, nil
	case ResourceAnalysisMetricTypeCoverage:
		var data CoverageMetricData
		if err := json.Unmarshal(m.Data, &data); err != nil {
			return nil, err
		}
		return data, nil
	case ResourceAnalysisMetricTypeOverall:
		return &OverallMetricData{}, nil
	default:
		return nil, errors.New("unsupported metric type")
	}
}

type ResourceMetricResult struct {
	SystemID           uuid.UUID        `json:"system_id" validate:"required"`
	SystemResourceID   string           `json:"system_resource_id" validate:"required"`
	SystemLastModified time.Time        `json:"system_last_modified" validate:"required"`
	Metrics            []AnalysisMetric `json:"metrics" validate:"required,dive"`
}

// AnalysisMetricValue describes the value of a particular metric at a specific point in time.
type AnalysisMetricValue struct {
	Timestamp time.Time   `json:"timestamp" validate:"required"`
	Value     float64     `json:"value" validate:"required"`
	Metadata  interface{} `json:"metadata,omitempty"` // Metadata can be of the metric metadata types (Quality, Duplicates, or Coverage).
}

// AnalysisMetric describes the metric along with its type.
type AnalysisMetric struct {
	AnalysisMetricValue
	Type ResourceAnalysisMetricType `json:"type" validate:"required"`
}

type AnalysisMetricAggregate struct {
	MetricType  ResourceAnalysisMetricType `db:"metric_type"`
	MetricDate  time.Time                  `db:"metric_date"`
	AvgValue    float64                    `db:"avg_value"`
	SumValue    float64                    `db:"sum_value"`
	MetricCount int                        `db:"metric_count"`
}

type AnalysisMetricExtResourceShapeAggregate struct {
	ID                    uuid.UUID                  `db:"id"`
	ResourceShapeID       uuid.UUID                  `db:"resource_shape_id,omitempty"`
	ResourceShapeName     string                     `db:"resource_shape_name"`
	SystemID              uuid.UUID                  `db:"system_id"`
	SystemResourceShapeID string                     `db:"system_resource_shape_id"`
	MetricType            ResourceAnalysisMetricType `db:"metric_type"`
	AvgMetricValue        float64                    `db:"avg_metric_value"`
	ResourceCount         int                        `db:"resource_count"`
}

// ResourceShapeWithContinuousAnalysis represents the resource shape and its associated external resource shape configured for continuous analysis.
type ResourceShapeWithContinuousAnalysis struct {
	ID                    uuid.UUID `json:"id"`
	SystemResourceShapeID string    `json:"system_resource_shape_id"`
}

// ProjectWithContinuousAnalysis represents the project and its associated resource shapes that are configured for continuous analysis.
type ProjectWithContinuousAnalysis struct {
	IqnectProjectID         uuid.UUID                             `json:"iqnect_project_id" db:"iqnect_project_id"`
	ExternalSystemProjectID string                                `json:"external_system_project_id" db:"external_system_project_id"`
	ResourceShapes          []ResourceShapeWithContinuousAnalysis `json:"resource_shapes" db:"resource_shapes"`
}

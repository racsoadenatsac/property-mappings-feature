package regexmapper

import (
	"context"
	"iqnect.ai/api/internal/model"
	"log/slog"
	"os"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/mock"
	"iqnect.ai/api/internal"
)

type MockShapeRepo struct{ mock.Mock }

var _ shapeRepository = (*MockShapeRepo)(nil) // compile-time guarantee

func (m *MockShapeRepo) GetResourceShapeByName(
	ctx context.Context, tenantID uuid.UUID, name string,
) (*model.ResourceShape, error) {
	args := m.Called(ctx, tenantID, name)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*model.ResourceShape), args.Error(1)
}

func (m *MockShapeRepo) GetExternalMappingRulesBySystemID(
	ctx context.Context, systemID uuid.UUID,
) ([]model.ExternalMappingRule, error) {
	args := m.Called(ctx, systemID)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).([]model.ExternalMappingRule), args.Error(1)
}

func TestRegexMapper_GetMappingRules_WithMockLogger(t *testing.T) {
	mockService := new(MockShapeRepo)
	mapper := &RegexMapper{repo: mockService}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	ctx := context.WithValue(context.Background(), internal.ContextKeyLogger, logger)

	mockService.On("GetResourceShapeByName", mock.Anything, mock.Anything, mock.Anything).Return(nil, nil)

	systemID := uuid.New()
	tenantID := uuid.New()

	externalResourceShapeName := "test-resource"

	mockService.On("GetExternalMappingRulesBySystemID", ctx, systemID).Return([]model.ExternalMappingRule{
		{
			Pattern:         "^test-resource$",
			ResourceShapeID: uuid.New(),
		},
	}, nil)

	resourceShapeID, err := mapper.GetMappedResourceShapeID(ctx, externalResourceShapeName, tenantID, systemID)

	assert.NoError(t, err)
	assert.NotEqual(t, nil, resourceShapeID)
	mockService.AssertExpectations(t)
}

func TestRegexMapper_GetMappingRules_MatchFound(t *testing.T) {
	mockService := new(MockShapeRepo)
	mapper := &RegexMapper{repo: mockService}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	ctx := context.WithValue(context.Background(), internal.ContextKeyLogger, logger)

	mockService.On("GetResourceShapeByName", mock.Anything, mock.Anything, mock.Anything).Return(nil, nil)

	systemID := uuid.New()
	tenantID := uuid.New()

	externalResourceShapeName := "test-resource"

	mockService.On("GetExternalMappingRulesBySystemID", ctx, systemID).Return([]model.ExternalMappingRule{
		{
			Pattern:         "^test-resource$",
			ResourceShapeID: uuid.New(),
		},
	}, nil)

	resourceShapeID, err := mapper.GetMappedResourceShapeID(ctx, externalResourceShapeName, tenantID, systemID)

	assert.NoError(t, err)
	assert.NotEqual(t, nil, resourceShapeID)
	mockService.AssertExpectations(t)
}

func TestRegexMapper_GetMappingRules_NoMatchFound(t *testing.T) {
	mockService := new(MockShapeRepo)
	mapper := &RegexMapper{repo: mockService}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	ctx := context.WithValue(context.Background(), internal.ContextKeyLogger, logger)

	mockService.On("GetResourceShapeByName", mock.Anything, mock.Anything, mock.Anything).Return(nil, nil)

	systemID := uuid.New()
	tenantID := uuid.New()

	externalResourceShapeName := "non-matching-resource"

	var result []model.ExternalMappingRule = nil
	var nilUUID *uuid.UUID = nil
	mockService.On("GetExternalMappingRulesBySystemID", ctx, systemID).Return(result, nil)

	resourceShapeID, err := mapper.GetMappedResourceShapeID(ctx, externalResourceShapeName, tenantID, systemID)

	assert.Error(t, err)
	assert.Equal(t, nilUUID, resourceShapeID)
	mockService.AssertExpectations(t)
}

func TestRegexMapper_GetMappingRules_InvalidRegexPattern(t *testing.T) {
	mockService := new(MockShapeRepo)
	mapper := &RegexMapper{repo: mockService}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	ctx := context.WithValue(context.Background(), internal.ContextKeyLogger, logger)

	mockService.On("GetResourceShapeByName", mock.Anything, mock.Anything, mock.Anything).Return(nil, nil)

	systemID := uuid.New()
	tenantID := uuid.New()
	externalResourceShapeName := "test-resource"

	var result []model.ExternalMappingRule = []model.ExternalMappingRule{
		{
			Pattern:         "[invalid-regex[", // Invalid regex pattern
			ResourceShapeID: uuid.New(),
		},
	}

	var nilUUID *uuid.UUID = nil
	mockService.On("GetExternalMappingRulesBySystemID", ctx, systemID).Return(result, nil)

	resourceShapeID, err := mapper.GetMappedResourceShapeID(ctx, externalResourceShapeName, tenantID, systemID)

	assert.Error(t, err)
	assert.Equal(t, nilUUID, resourceShapeID)
	mockService.AssertExpectations(t)
}

func TestRegexMapper_Initialize_NilService(t *testing.T) {
	mapper := NewRegexMapper(nil)

	assert.NotEqual(t, nil, mapper)
}

func TestRegexMapper_GetMappingRules_EmptyResourceName(t *testing.T) {
	mapper := &RegexMapper{}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	ctx := context.WithValue(context.Background(), internal.ContextKeyLogger, logger)

	systemID := uuid.New()
	tenantID := uuid.New()

	var nilUUID *uuid.UUID = nil
	resourceShapeID, err := mapper.GetMappedResourceShapeID(ctx, "", tenantID, systemID)

	assert.Error(t, err)
	assert.Equal(t, nilUUID, resourceShapeID)
	assert.Equal(t, "externalResourceShapeName cannot be empty", err.Error())
}

func TestRegexMapper_GetMappingRules_NilSystemID(t *testing.T) {
	mapper := &RegexMapper{}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	ctx := context.WithValue(context.Background(), internal.ContextKeyLogger, logger)

	var nilUUID *uuid.UUID = nil
	resourceShapeID, err := mapper.GetMappedResourceShapeID(ctx, "test-resource", uuid.Nil, uuid.Nil)

	assert.Error(t, err)
	assert.Equal(t, nilUUID, resourceShapeID)
	assert.Equal(t, "systemID cannot be nil", err.Error())
}

// Test ApplyPropertyMappings with one_to_one transformation
func TestRegexMapper_ApplyPropertyMappings_OneToOne(t *testing.T) {
	mockService := new(MockShapeRepo)
	mapper := &RegexMapper{repo: mockService}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	ctx := context.WithValue(context.Background(), internal.ContextKeyLogger, logger)

	systemID := uuid.New()
	externalResourceShapeName := "external-issue-123"

	// Create property mapping with one_to_one transformation
	transformation := []byte(`{"type":"one_to_one"}`)
	mockService.On("GetExternalMappingRulesBySystemID", ctx, systemID).Return([]model.ExternalMappingRule{
		{
			Pattern:         "^external-issue-.*$",
			ResourceShapeID: uuid.New(),
			PropertyMappings: []model.PropertyMapping{
				{
					SourcePropertyName: "external_title",
					TargetPropertyName: "title",
					Transformation:     transformation,
				},
				{
					SourcePropertyName: "external_desc",
					TargetPropertyName: "description",
					Transformation:     transformation,
				},
			},
		},
	}, nil)

	fieldValues := map[string]interface{}{
		"external_title": "Test Issue",
		"external_desc":  "This is a test",
		"other_field":    "ignored",
	}

	result, err := mapper.ApplyPropertyMappings(ctx, externalResourceShapeName, systemID, fieldValues)

	assert.NoError(t, err)
	assert.Equal(t, "Test Issue", result["title"])
	assert.Equal(t, "This is a test", result["description"])
	assert.NotContains(t, result, "other_field")
	mockService.AssertExpectations(t)
}

// Test ApplyPropertyMappings with uppercase transformation
func TestRegexMapper_ApplyPropertyMappings_Uppercase(t *testing.T) {
	mockService := new(MockShapeRepo)
	mapper := &RegexMapper{repo: mockService}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	ctx := context.WithValue(context.Background(), internal.ContextKeyLogger, logger)

	systemID := uuid.New()
	externalResourceShapeName := "jira-issue-456"

	transformation := []byte(`{"type":"uppercase"}`)
	mockService.On("GetExternalMappingRulesBySystemID", ctx, systemID).Return([]model.ExternalMappingRule{
		{
			Pattern:         "^jira-issue-.*$",
			ResourceShapeID: uuid.New(),
			PropertyMappings: []model.PropertyMapping{
				{
					SourcePropertyName: "summary",
					TargetPropertyName: "title",
					Transformation:     transformation,
				},
			},
		},
	}, nil)

	fieldValues := map[string]interface{}{
		"summary": "fix urgent bug",
	}

	result, err := mapper.ApplyPropertyMappings(ctx, externalResourceShapeName, systemID, fieldValues)

	assert.NoError(t, err)
	assert.Equal(t, "FIX URGENT BUG", result["title"])
	mockService.AssertExpectations(t)
}

// Test ApplyPropertyMappings with lowercase transformation
func TestRegexMapper_ApplyPropertyMappings_Lowercase(t *testing.T) {
	mockService := new(MockShapeRepo)
	mapper := &RegexMapper{repo: mockService}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	ctx := context.WithValue(context.Background(), internal.ContextKeyLogger, logger)

	systemID := uuid.New()
	externalResourceShapeName := "system-item-789"

	transformation := []byte(`{"type":"lowercase"}`)
	mockService.On("GetExternalMappingRulesBySystemID", ctx, systemID).Return([]model.ExternalMappingRule{
		{
			Pattern:         "^system-item-.*$",
			ResourceShapeID: uuid.New(),
			PropertyMappings: []model.PropertyMapping{
				{
					SourcePropertyName: "STATUS",
					TargetPropertyName: "status",
					Transformation:     transformation,
				},
			},
		},
	}, nil)

	fieldValues := map[string]interface{}{
		"STATUS": "OPEN",
	}

	result, err := mapper.ApplyPropertyMappings(ctx, externalResourceShapeName, systemID, fieldValues)

	assert.NoError(t, err)
	assert.Equal(t, "open", result["status"])
	mockService.AssertExpectations(t)
}

// Test ApplyPropertyMappings with value_map transformation
func TestRegexMapper_ApplyPropertyMappings_ValueMap(t *testing.T) {
	mockService := new(MockShapeRepo)
	mapper := &RegexMapper{repo: mockService}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	ctx := context.WithValue(context.Background(), internal.ContextKeyLogger, logger)

	systemID := uuid.New()
	externalResourceShapeName := "jira-ticket-001"

	transformation := []byte(`{"type":"value_map","mappings":{"1":"Open","2":"In Progress","3":"Closed"}}`)
	mockService.On("GetExternalMappingRulesBySystemID", ctx, systemID).Return([]model.ExternalMappingRule{
		{
			Pattern:         "^jira-ticket-.*$",
			ResourceShapeID: uuid.New(),
			PropertyMappings: []model.PropertyMapping{
				{
					SourcePropertyName: "status_code",
					TargetPropertyName: "status",
					Transformation:     transformation,
				},
			},
		},
	}, nil)

	fieldValues := map[string]interface{}{
		"status_code": "2",
	}

	result, err := mapper.ApplyPropertyMappings(ctx, externalResourceShapeName, systemID, fieldValues)

	assert.NoError(t, err)
	assert.Equal(t, "In Progress", result["status"])
	mockService.AssertExpectations(t)
}

// Test ApplyPropertyMappings with value_map transformation using integer values
func TestRegexMapper_ApplyPropertyMappings_ValueMap_IntegerKey(t *testing.T) {
	mockService := new(MockShapeRepo)
	mapper := &RegexMapper{repo: mockService}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	ctx := context.WithValue(context.Background(), internal.ContextKeyLogger, logger)

	systemID := uuid.New()
	externalResourceShapeName := "system-record-999"

	transformation := []byte(`{"type":"value_map","mappings":{"1":"Low","2":"Medium","3":"High"}}`)
	mockService.On("GetExternalMappingRulesBySystemID", ctx, systemID).Return([]model.ExternalMappingRule{
		{
			Pattern:         "^system-record-.*$",
			ResourceShapeID: uuid.New(),
			PropertyMappings: []model.PropertyMapping{
				{
					SourcePropertyName: "priority_num",
					TargetPropertyName: "priority",
					Transformation:     transformation,
				},
			},
		},
	}, nil)

	fieldValues := map[string]interface{}{
		"priority_num": 3,
	}

	result, err := mapper.ApplyPropertyMappings(ctx, externalResourceShapeName, systemID, fieldValues)

	assert.NoError(t, err)
	assert.Equal(t, "High", result["priority"])
	mockService.AssertExpectations(t)
}

// Test ApplyPropertyMappings with concatenate transformation
func TestRegexMapper_ApplyPropertyMappings_Concatenate(t *testing.T) {
	mockService := new(MockShapeRepo)
	mapper := &RegexMapper{repo: mockService}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	ctx := context.WithValue(context.Background(), internal.ContextKeyLogger, logger)

	systemID := uuid.New()
	externalResourceShapeName := "user-profile-123"

	transformation := []byte(`{"type":"concatenate","fields":["first_name","last_name"],"separator":" "}`)
	mockService.On("GetExternalMappingRulesBySystemID", ctx, systemID).Return([]model.ExternalMappingRule{
		{
			Pattern:         "^user-profile-.*$",
			ResourceShapeID: uuid.New(),
			PropertyMappings: []model.PropertyMapping{
				{
					SourcePropertyName: "first_name",
					TargetPropertyName: "full_name",
					Transformation:     transformation,
				},
			},
		},
	}, nil)

	fieldValues := map[string]interface{}{
		"first_name": "John",
		"last_name":  "Doe",
	}

	result, err := mapper.ApplyPropertyMappings(ctx, externalResourceShapeName, systemID, fieldValues)

	assert.NoError(t, err)
	assert.Equal(t, "John Doe", result["full_name"])
	mockService.AssertExpectations(t)
}

// Test ApplyPropertyMappings with concatenate using custom separator
func TestRegexMapper_ApplyPropertyMappings_Concatenate_CustomSeparator(t *testing.T) {
	mockService := new(MockShapeRepo)
	mapper := &RegexMapper{repo: mockService}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	ctx := context.WithValue(context.Background(), internal.ContextKeyLogger, logger)

	systemID := uuid.New()
	externalResourceShapeName := "address-record-456"

	transformation := []byte(`{"type":"concatenate","fields":["city","state","zip"],"separator":", "}`)
	mockService.On("GetExternalMappingRulesBySystemID", ctx, systemID).Return([]model.ExternalMappingRule{
		{
			Pattern:         "^address-record-.*$",
			ResourceShapeID: uuid.New(),
			PropertyMappings: []model.PropertyMapping{
				{
					SourcePropertyName: "city",
					TargetPropertyName: "location",
					Transformation:     transformation,
				},
			},
		},
	}, nil)

	fieldValues := map[string]interface{}{
		"city":  "San Francisco",
		"state": "CA",
		"zip":   "94102",
	}

	result, err := mapper.ApplyPropertyMappings(ctx, externalResourceShapeName, systemID, fieldValues)

	assert.NoError(t, err)
	assert.Equal(t, "San Francisco, CA, 94102", result["location"])
	mockService.AssertExpectations(t)
}

// Test ApplyPropertyMappings with multiple transformations
func TestRegexMapper_ApplyPropertyMappings_MultipleTransformations(t *testing.T) {
	mockService := new(MockShapeRepo)
	mapper := &RegexMapper{repo: mockService}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	ctx := context.WithValue(context.Background(), internal.ContextKeyLogger, logger)

	systemID := uuid.New()
	externalResourceShapeName := "complex-resource-789"

	mockService.On("GetExternalMappingRulesBySystemID", ctx, systemID).Return([]model.ExternalMappingRule{
		{
			Pattern:         "^complex-resource-.*$",
			ResourceShapeID: uuid.New(),
			PropertyMappings: []model.PropertyMapping{
				{
					SourcePropertyName: "raw_title",
					TargetPropertyName: "title",
					Transformation:     []byte(`{"type":"uppercase"}`),
				},
				{
					SourcePropertyName: "state",
					TargetPropertyName: "status",
					Transformation:     []byte(`{"type":"value_map","mappings":{"open":"Open","working":"In Progress","completed":"Closed"}}`),
				},
				{
					SourcePropertyName: "importance",
					TargetPropertyName: "priority",
					Transformation:     []byte(`{"type":"lowercase"}`),
				},
			},
		},
	}, nil)

	fieldValues := map[string]interface{}{
		"raw_title":  "urgent fix needed",
		"state":      "working",
		"importance": "HIGH",
	}

	result, err := mapper.ApplyPropertyMappings(ctx, externalResourceShapeName, systemID, fieldValues)

	assert.NoError(t, err)
	assert.Equal(t, "URGENT FIX NEEDED", result["title"])
	assert.Equal(t, "In Progress", result["status"])
	assert.Equal(t, "high", result["priority"])
	mockService.AssertExpectations(t)
}

// Test ApplyPropertyMappings with no matching rule
func TestRegexMapper_ApplyPropertyMappings_NoMatchingRule(t *testing.T) {
	mockService := new(MockShapeRepo)
	mapper := &RegexMapper{repo: mockService}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	ctx := context.WithValue(context.Background(), internal.ContextKeyLogger, logger)

	systemID := uuid.New()
	externalResourceShapeName := "unknown-resource"

	mockService.On("GetExternalMappingRulesBySystemID", ctx, systemID).Return([]model.ExternalMappingRule{
		{
			Pattern:          "^jira-.*$",
			ResourceShapeID:  uuid.New(),
			PropertyMappings: []model.PropertyMapping{},
		},
	}, nil)

	fieldValues := map[string]interface{}{
		"title": "Test",
	}

	result, err := mapper.ApplyPropertyMappings(ctx, externalResourceShapeName, systemID, fieldValues)

	assert.NoError(t, err)
	assert.Equal(t, fieldValues, result) // Should return original field values unchanged
	mockService.AssertExpectations(t)
}

// Test ApplyPropertyMappings with missing source field
func TestRegexMapper_ApplyPropertyMappings_MissingSourceField(t *testing.T) {
	mockService := new(MockShapeRepo)
	mapper := &RegexMapper{repo: mockService}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	ctx := context.WithValue(context.Background(), internal.ContextKeyLogger, logger)

	systemID := uuid.New()
	externalResourceShapeName := "test-resource"

	transformation := []byte(`{"type":"one_to_one"}`)
	mockService.On("GetExternalMappingRulesBySystemID", ctx, systemID).Return([]model.ExternalMappingRule{
		{
			Pattern:         "^test-.*$",
			ResourceShapeID: uuid.New(),
			PropertyMappings: []model.PropertyMapping{
				{
					SourcePropertyName: "missing_field",
					TargetPropertyName: "title",
					Transformation:     transformation,
				},
			},
		},
	}, nil)

	fieldValues := map[string]interface{}{
		"other_field": "value",
	}

	result, err := mapper.ApplyPropertyMappings(ctx, externalResourceShapeName, systemID, fieldValues)

	assert.NoError(t, err)
	assert.NotContains(t, result, "title") // Missing source field should not produce target field
	mockService.AssertExpectations(t)
}

// Test ApplyPropertyMappings with nil field values
func TestRegexMapper_ApplyPropertyMappings_NilFieldValues(t *testing.T) {
	mockService := new(MockShapeRepo)
	mapper := &RegexMapper{repo: mockService}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	ctx := context.WithValue(context.Background(), internal.ContextKeyLogger, logger)

	systemID := uuid.New()
	externalResourceShapeName := "test-resource"

	result, err := mapper.ApplyPropertyMappings(ctx, externalResourceShapeName, systemID, nil)

	assert.NoError(t, err)
	assert.NotNil(t, result)
	assert.Empty(t, result) // Should return empty map
}

// Test ApplyPropertyMappings with empty external resource shape name
func TestRegexMapper_ApplyPropertyMappings_EmptyResourceName(t *testing.T) {
	mapper := &RegexMapper{}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	ctx := context.WithValue(context.Background(), internal.ContextKeyLogger, logger)

	systemID := uuid.New()
	fieldValues := map[string]interface{}{"test": "value"}

	result, err := mapper.ApplyPropertyMappings(ctx, "", systemID, fieldValues)

	assert.Error(t, err)
	assert.Nil(t, result)
	assert.Equal(t, "externalResourceShapeName cannot be empty", err.Error())
}

// Test ApplyPropertyMappings with nil system ID
func TestRegexMapper_ApplyPropertyMappings_NilSystemID(t *testing.T) {
	mapper := &RegexMapper{}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	ctx := context.WithValue(context.Background(), internal.ContextKeyLogger, logger)

	fieldValues := map[string]interface{}{"test": "value"}

	result, err := mapper.ApplyPropertyMappings(ctx, "test-resource", uuid.Nil, fieldValues)

	assert.Error(t, err)
	assert.Nil(t, result)
	assert.Equal(t, "systemID cannot be nil", err.Error())
}

// Test ApplyPropertyMappings with priority ordering
func TestRegexMapper_ApplyPropertyMappings_PriorityOrdering(t *testing.T) {
	mockService := new(MockShapeRepo)
	mapper := &RegexMapper{repo: mockService}

	logger := slog.New(slog.NewTextHandler(os.Stdout, nil))
	ctx := context.WithValue(context.Background(), internal.ContextKeyLogger, logger)

	systemID := uuid.New()
	externalResourceShapeName := "priority-test-123"

	// Rules are returned by priority descending (higher priority first)
	mockService.On("GetExternalMappingRulesBySystemID", ctx, systemID).Return([]model.ExternalMappingRule{
		{
			Pattern:         "^priority-test-.*$",
			Priority:        200,
			ResourceShapeID: uuid.New(),
			PropertyMappings: []model.PropertyMapping{
				{
					SourcePropertyName: "value",
					TargetPropertyName: "status",
					Transformation:     []byte(`{"type":"uppercase"}`),
				},
			},
		},
		{
			Pattern:         "^priority-test-.*$",
			Priority:        1,
			ResourceShapeID: uuid.New(),
			PropertyMappings: []model.PropertyMapping{
				{
					SourcePropertyName: "value",
					TargetPropertyName: "status",
					Transformation:     []byte(`{"type":"lowercase"}`),
				},
			},
		},
	}, nil)

	fieldValues := map[string]interface{}{
		"value": "Test",
	}

	result, err := mapper.ApplyPropertyMappings(ctx, externalResourceShapeName, systemID, fieldValues)

	assert.NoError(t, err)
	assert.Equal(t, "TEST", result["status"]) // Should use high priority rule (uppercase)
	mockService.AssertExpectations(t)
}

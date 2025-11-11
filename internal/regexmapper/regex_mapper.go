package regexmapper

import (
	"context"
	"encoding/json"
	"fmt"
	"iqnect.ai/api/internal/model"
	"regexp"
	"strings"

	"github.com/google/uuid"

	"iqnect.ai/api/internal"
	"iqnect.ai/api/internal/repository"
	r "iqnect.ai/api/internal/repository"
)

// shapeRepository defines the methods required to interact with the resource shape repository.
type shapeRepository interface {
	GetResourceShapeByName(ctx context.Context, tenantID uuid.UUID, name string) (*model.ResourceShape, error)
	GetExternalMappingRulesBySystemID(ctx context.Context, systemID uuid.UUID) ([]model.ExternalMappingRule, error)
}

type RegexMapper struct {
	repo shapeRepository
}

// NewRegexMapper creates a new RegexMapper instance.
// It initializes the RegexMapper with the given ResourceShapeService.
// It returns an error if the context or ResourceShapeService is nil.
// It also returns an error if the ResourceShapeService is not initialized.
// It returns nil if the RegexMapper is successfully initialized.
func NewRegexMapper(resourceShapeRepo r.EntitiesRepository) *RegexMapper {
	if resourceShapeRepo == nil {
		return nil
	}

	return &RegexMapper{
		repo: resourceShapeRepo,
	}
}

// GetMappedResourceShapeID implements the ExternalMappingRule interface.
// It returns the resource shape ID that matches the given external resource shape name and system ID.
// It returns an error if the context or externalResourceShapeName or systemID is nil.
func (r *RegexMapper) GetMappedResourceShapeID(ctx context.Context, externalResourceShapeName string, tenantID uuid.UUID, systemID uuid.UUID) (*uuid.UUID, error) {
	logger := internal.GetLoggerFromContext(ctx, "function", "RegexMapper.GetMappingRules")

	if ctx == nil {
		logger.Error("context cannot be nil")
		return nil, fmt.Errorf("context cannot be nil")
	}
	if externalResourceShapeName == "" {
		logger.Error("externalResourceShapeName cannot be empty")
		return nil, fmt.Errorf("externalResourceShapeName cannot be empty")
	}
	if systemID == uuid.Nil {
		logger.Error("systemID cannot be nil")
		return nil, fmt.Errorf("systemID cannot be nil")
	}
	if tenantID == uuid.Nil {
		logger.Error("tenantId cannot be nil")
		return nil, fmt.Errorf("tenantId cannot be nil")
	}

	// First try to get the resource shape by its name directly from the repository
	// This is the most efficient way to find a resource shape if it exists
	rs, err := r.repo.GetResourceShapeByName(ctx, tenantID, externalResourceShapeName)
	if err != nil {
		logger.Debug("resource shape not found by name", "external_resource_shape_name", externalResourceShapeName, "error", err)
	}
	if rs != nil {
		return &rs.ID, nil // If found, return the resource shape ID directly
	}

	// Get all external mapping rules for the given system
	externalMappingRules, err := r.repo.GetExternalMappingRulesBySystemID(ctx, systemID)
	if err != nil {
		logger.Error("error getting external mapping rules", "error", err)
		return nil, err
	}

	// Iterate over the rules and check if the external resource shape name matches the pattern
	// The results are sorted by priority, so we can stop at the first match
	// The pattern is a regular expression, so we need to compile it and match it against the external resource shape name
	// If a match is found, return the resource shape ID
	// If no match is found, return nil UUID
	for _, rule := range externalMappingRules {
		compiledRegex, err := regexp.Compile(rule.Pattern)
		if err != nil {
			logger.Error("error compiling regex", "pattern", rule.Pattern, "error", err)
			continue // If regex compilation fails, skip this rule and continue to the next one
		}
		if compiledRegex.MatchString(externalResourceShapeName) {
			logger.Info("matched regex pattern", "pattern", rule.Pattern, "resourceShapeID", rule.ResourceShapeID, "externalResourceShapeName", externalResourceShapeName)
			return &rule.ResourceShapeID, nil
		}
	}

	// If no match, return not exists.
	return nil, repository.ErrNotExist
}

// ApplyPropertyMappings applies property mappings to a resource's field values based on the external resource shape name.
// It finds the matching mapping rule using the external resource shape name and system ID,
// then applies each property mapping transformation to produce normalized field values.
func (r *RegexMapper) ApplyPropertyMappings(ctx context.Context, externalResourceShapeName string, systemID uuid.UUID, fieldValues map[string]interface{}) (map[string]interface{}, error) {
	logger := internal.GetLoggerFromContext(ctx, "function", "RegexMapper.ApplyPropertyMappings")

	if ctx == nil {
		logger.Error("context cannot be nil")
		return nil, fmt.Errorf("context cannot be nil")
	}
	if externalResourceShapeName == "" {
		logger.Error("externalResourceShapeName cannot be empty")
		return nil, fmt.Errorf("externalResourceShapeName cannot be empty")
	}
	if systemID == uuid.Nil {
		logger.Error("systemID cannot be nil")
		return nil, fmt.Errorf("systemID cannot be nil")
	}
	if fieldValues == nil {
		// Return empty map if no field values provided
		return make(map[string]interface{}), nil
	}

	// Get all external mapping rules for the given system
	externalMappingRules, err := r.repo.GetExternalMappingRulesBySystemID(ctx, systemID)
	if err != nil {
		logger.Error("error getting external mapping rules", "error", err)
		return nil, err
	}

	// Find the first matching rule by pattern (rules are sorted by priority)
	var matchedRule *model.ExternalMappingRule
	for _, rule := range externalMappingRules {
		compiledRegex, err := regexp.Compile(rule.Pattern)
		if err != nil {
			logger.Error("error compiling regex", "pattern", rule.Pattern, "error", err)
			continue // If regex compilation fails, skip this rule and continue to the next one
		}
		if compiledRegex.MatchString(externalResourceShapeName) {
			logger.Info("matched regex pattern for property mappings", "pattern", rule.Pattern, "externalResourceShapeName", externalResourceShapeName)
			matchedRule = &rule
			break
		}
	}

	// If no matching rule found, return the original field values unchanged
	if matchedRule == nil {
		logger.Debug("no matching property mapping rule found", "externalResourceShapeName", externalResourceShapeName)
		return fieldValues, nil
	}

	// If the rule has no property mappings, return original field values
	if len(matchedRule.PropertyMappings) == 0 {
		logger.Debug("matched rule has no property mappings", "ruleID", matchedRule.ID)
		return fieldValues, nil
	}

	// Apply each property mapping transformation
	normalizedFields := make(map[string]interface{})
	for _, mapping := range matchedRule.PropertyMappings {
		// Apply the transformation based on the type
		transformedValue, err := applyTransformation(ctx, mapping, fieldValues)
		if err != nil {
			logger.Error("error applying transformation", "mapping", mapping, "error", err)
			continue // Skip this mapping on error
		}

		// Only add to normalized fields if transformation produced a value
		if transformedValue != nil {
			normalizedFields[mapping.TargetPropertyName] = transformedValue
		}
	}

	return normalizedFields, nil
}

// applyTransformation applies a single property mapping transformation to the field values
func applyTransformation(ctx context.Context, mapping model.PropertyMapping, fieldValues map[string]interface{}) (interface{}, error) {
	logger := internal.GetLoggerFromContext(ctx, "function", "applyTransformation")

	// Parse the transformation JSON
	var transformation model.PropertyTransformation
	if err := json.Unmarshal(mapping.Transformation, &transformation); err != nil {
		logger.Error("error unmarshaling transformation", "error", err)
		return nil, fmt.Errorf("error unmarshaling transformation: %w", err)
	}

	switch transformation.Type {
	case model.TransformationOneToOne:
		// Direct mapping: source property -> target property
		return fieldValues[mapping.SourcePropertyName], nil

	case model.TransformationUppercase:
		// Convert string value to uppercase
		sourceValue, ok := fieldValues[mapping.SourcePropertyName]
		if !ok || sourceValue == nil {
			return nil, nil // Source field not found or nil
		}
		strValue, ok := sourceValue.(string)
		if !ok {
			logger.Warn("uppercase transformation requires string value", "sourceProperty", mapping.SourcePropertyName, "type", fmt.Sprintf("%T", sourceValue))
			return sourceValue, nil // Return original value if not a string
		}
		return strings.ToUpper(strValue), nil

	case model.TransformationLowercase:
		// Convert string value to lowercase
		sourceValue, ok := fieldValues[mapping.SourcePropertyName]
		if !ok || sourceValue == nil {
			return nil, nil // Source field not found or nil
		}
		strValue, ok := sourceValue.(string)
		if !ok {
			logger.Warn("lowercase transformation requires string value", "sourceProperty", mapping.SourcePropertyName, "type", fmt.Sprintf("%T", sourceValue))
			return sourceValue, nil // Return original value if not a string
		}
		return strings.ToLower(strValue), nil

	case model.TransformationValueMap:
		// Map source value to target value using the mappings dictionary
		sourceValue, ok := fieldValues[mapping.SourcePropertyName]
		if !ok || sourceValue == nil {
			return nil, nil // Source field not found or nil
		}

		if transformation.Mappings == nil {
			logger.Error("value_map transformation requires mappings", "sourceProperty", mapping.SourcePropertyName)
			return nil, fmt.Errorf("value_map transformation requires mappings")
		}

		// Convert source value to string for lookup
		sourceKey := fmt.Sprintf("%v", sourceValue)

		// Look up the mapped value
		if mappedValue, exists := transformation.Mappings[sourceKey]; exists {
			return mappedValue, nil
		}

		// If no mapping found, return nil (or could return original value)
		logger.Debug("no mapping found for value", "sourceProperty", mapping.SourcePropertyName, "sourceValue", sourceKey)
		return nil, nil

	case model.TransformationConcatenate:
		// Concatenate multiple source fields with a separator
		if transformation.Fields == nil || len(transformation.Fields) == 0 {
			logger.Error("concatenate transformation requires fields", "sourceProperty", mapping.SourcePropertyName)
			return nil, fmt.Errorf("concatenate transformation requires fields")
		}

		var parts []string
		for _, fieldName := range transformation.Fields {
			if fieldValue, ok := fieldValues[fieldName]; ok && fieldValue != nil {
				parts = append(parts, fmt.Sprintf("%v", fieldValue))
			}
		}

		if len(parts) == 0 {
			return nil, nil // No fields had values
		}

		separator := transformation.Separator
		if separator == "" {
			separator = "" // Default to no separator
		}

		return strings.Join(parts, separator), nil

	default:
		logger.Error("unknown transformation type", "type", transformation.Type)
		return nil, fmt.Errorf("unknown transformation type: %s", transformation.Type)
	}
}

package dto

import (
	"encoding/json"
	"errors"
	"time"

	"iqnect.ai/api/internal/model"

	"github.com/google/uuid"
)

type ResourceShapeResponse struct {
	ID             uuid.UUID                       `json:"id"`
	Name           string                          `json:"name"`
	Parents        []model.ResourceShapeReference  `json:"parents"`
	Title          string                          `json:"title"`
	Description    string                          `json:"description"`
	WritingRules   string                          `json:"writing_rules"`
	Properties     []ResourceShapePropertyResponse `json:"properties"`
	EffectiveShape EffectiveResourceShapeResponse  `json:"effective_shape"`
	CreatedOn      time.Time                       `json:"created_on"`
	CreatedBy      model.UserReference             `json:"created_by"`
	ModifiedBy     model.UserReference             `json:"modified_by"`
	ModifiedOn     time.Time                       `json:"modified_on,omitempty"`
}

type ResourceShapeCreateRequest struct {
	Name string `json:"name" validate:"required,min=1"`
	// ParentID is the ID of the parent ResourceShape, if any.
	ParentID     *uuid.UUID                     `json:"parent_id,omitempty" validate:"omitempty,uuid4"`
	Title        string                         `json:"title,omitempty" validate:"omitempty"`
	Description  string                         `json:"description,omitempty" validate:"omitempty"`
	WritingRules string                         `json:"writing_rules,omitempty" validate:"omitempty"`
	Properties   []ResourceShapePropertyRequest `json:"properties,omitempty" validate:"dive,omitempty"`
}

type ResourceShapeUpdateRequest struct {
	Name         *string                        `json:"name,omitempty" validate:"omitempty,min=1"`
	ParentID     *uuid.UUID                     `json:"parent_id,omitempty" validate:"omitempty,uuid4"`
	Title        *string                        `json:"title,omitempty" validate:"omitempty"`
	Description  *string                        `json:"description,omitempty" validate:"omitempty"`
	WritingRules *string                        `json:"writing_rules,omitempty" validate:"omitempty"`
	Properties   []ResourceShapePropertyRequest `json:"properties,omitempty" validate:"dive,omitempty,required"`

	parentIDProvided bool // true ⇢ "parent_id" key existed in JSON
}

// ParentIDProvided reports whether the PATCH payload contained the "parent_id" field (with null *or* a value).
// This is useful as we need to be able to both clear the parent ID (by setting it to null), set it to a new value,
// or leave it unchanged (by not including the "parent_id" key at all).
func (r *ResourceShapeUpdateRequest) ParentIDProvided() bool {
	return r.parentIDProvided
}

// UnmarshalJSON customises behaviour for parent_id so we can distinguish
//   - key absent             ⇢ parentIDProvided = false
//   - "parent_id": null      ⇢ parentIDProvided = true,  ParentID = nil
//   - "parent_id": "<uuid>"  ⇢ parentIDProvided = true,  ParentID = &uuid
func (r *ResourceShapeUpdateRequest) UnmarshalJSON(data []byte) error {
	// Hold raw objects to detect presence
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}

	// Unmarshal known fields with an alias to avoid recursion
	type Alias ResourceShapeUpdateRequest
	var aux Alias
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}

	// Copy parsed simple fields
	*r = ResourceShapeUpdateRequest(aux)

	// Handle parent_id presence/absence explicitly
	if v, ok := raw["parent_id"]; ok {
		r.parentIDProvided = true
		if string(v) == "null" {
			// Explicit null → leave ParentID as nil
			return nil
		}
		// Non-null → parse UUID
		var id uuid.UUID
		if err := json.Unmarshal(v, &id); err != nil {
			return errors.New(`parent_id must be null or a valid UUID`)
		}
		r.ParentID = &id
	}

	return nil
}

// PropertyMappingRequest represents a property mapping in create/update requests
type PropertyMappingRequest struct {
	ID                 *uuid.UUID      `json:"id,omitempty"` // Optional for updates
	SourcePropertyName string          `json:"source_property_name" validate:"required"`
	TargetPropertyName string          `json:"target_property_name" validate:"required"`
	Transformation     json.RawMessage `json:"transformation" validate:"required"`
}

// PropertyMappingResponse represents a property mapping in responses
type PropertyMappingResponse struct {
	ID                 uuid.UUID           `json:"id"`
	MappingRuleID      uuid.UUID           `json:"mapping_rule_id"`
	SourcePropertyName string              `json:"source_property_name"`
	TargetPropertyName string              `json:"target_property_name"`
	Transformation     json.RawMessage     `json:"transformation"`
	CreatedOn          time.Time           `json:"created_on"`
	ModifiedOn         time.Time           `json:"modified_on"`
	CreatedBy          model.UserReference `json:"created_by"`
	ModifiedBy         model.UserReference `json:"modified_by"`
}

type ResourceShapeExternalMappingRuleCreateRequest struct {
	ResourceShapeID  uuid.UUID                `json:"resource_shape_id" validate:"required,uuid4"`
	SystemID         uuid.UUID                `json:"system_id" validate:"required,uuid4"`
	Priority         int                      `json:"priority" validate:"required"`
	Pattern          string                   `json:"pattern" validate:"required"`
	PropertyMappings []PropertyMappingRequest `json:"property_mappings,omitempty" validate:"dive"`
}

type ResourceShapeExternalMappingRuleUpdateRequest struct {
	ResourceShapeID  *uuid.UUID               `json:"resource_shape_id" validate:"required,uuid4"`
	SystemID         *uuid.UUID               `json:"system_id" validate:"required,uuid4"`
	Priority         *int                     `json:"priority" validate:"required"`
	Pattern          *string                  `json:"pattern" validate:"required"`
	PropertyMappings []PropertyMappingRequest `json:"property_mappings,omitempty" validate:"dive"`
}

type ResourceShapeExternalMappingRuleResponse struct {
	ID               uuid.UUID                 `json:"id,omitempty" validate:"omitempty,uuid4"`
	ResourceShapeID  uuid.UUID                 `json:"resource_shape_id" validate:"required,uuid4"`
	SystemID         uuid.UUID                 `json:"system_id" validate:"required,uuid4"`
	Priority         int                       `json:"priority" validate:"required"`
	Pattern          string                    `json:"pattern" validate:"required"`
	PropertyMappings []PropertyMappingResponse `json:"property_mappings"`
	CreatedOn        time.Time                 `json:"created_on,omitempty"`
	ModifiedOn       time.Time                 `json:"modified_on,omitempty"`
	CreatedBy        model.UserReference       `json:"created_by,omitempty"`
	ModifiedBy       model.UserReference       `json:"modified_by,omitempty"`
}

type ExternalMappingRuleFilter struct {
	ID              uuid.UUID `json:"id,omitempty"`                // If the ID is provided, it will return the rule with the given ID
	SystemID        uuid.UUID `json:"system_id,omitempty"`         // If the system ID is provided, it will return all rules for the given system
	ResourceShapeID uuid.UUID `json:"resource_shape_id,omitempty"` // If the system and resource shape ID are provided, it will return all rules for the given resource shape
}

type ResourceShapePropertyRequest struct {
	Name               string          `json:"name" validate:"required,min=1"`
	PropertyDefinition string          `json:"property_definition" validate:"required,uri"`
	Title              string          `json:"title,omitempty"`
	Description        string          `json:"description,omitempty"`
	Occurs             string          `json:"occurs" validate:"required,oneof=EXACTLY_ONE ONE_OR_MANY ZERO_OR_MANY ZERO_OR_ONE"`
	ValueType          string          `json:"value_type,omitempty"`
	ReadOnly           bool            `json:"read_only,omitempty"`
	Hidden             bool            `json:"hidden,omitempty"`
	MaxSize            *int            `json:"max_size,omitempty"`
	AllowedValues      json.RawMessage `json:"allowed_values,omitempty"`
	DefaultValue       json.RawMessage `json:"default_value,omitempty"`
	TargetValueShapeID *uuid.UUID      `json:"target_value_shape_id,omitempty" validate:"omitempty,uuid4"`
}

type ResourceShapePropertyResponse struct {
	ResourceShapePropertyRequest
	InheritedFrom *uuid.UUID          `json:"inherited_from,omitempty"`
	CreatedOn     time.Time           `json:"created_on"`
	ModifiedOn    time.Time           `json:"modified_on"`
	CreatedBy     model.UserReference `json:"created_by"`
	ModifiedBy    model.UserReference `json:"modified_by"`
}

func (dto *ResourceShapePropertyRequest) ToModel(resourceShapeID uuid.UUID, userRef model.UserReference) *model.ResourceShapeProperty {
	now := time.Now()
	return &model.ResourceShapeProperty{
		ResourceShapeID:    resourceShapeID,
		Name:               dto.Name,
		PropertyDefinition: dto.PropertyDefinition,
		Title:              dto.Title,
		Description:        dto.Description,
		Occurs:             model.PropertyOccurs(dto.Occurs),
		ValueType:          dto.ValueType,
		ReadOnly:           dto.ReadOnly,
		Hidden:             dto.Hidden,
		MaxSize:            dto.MaxSize,
		AllowedValues:      dto.AllowedValues,
		DefaultValue:       dto.DefaultValue,
		TargetValueShapeID: dto.TargetValueShapeID,
		CreatedOn:          now,
		ModifiedOn:         now,
		CreatedBy:          userRef,
		ModifiedBy:         userRef,
	}
}

// ResourceShapePropertyFromModel converts the internal model to the DTO for API responses
func ResourceShapePropertyFromModel(prop *model.ResourceShapeProperty) *ResourceShapePropertyResponse {
	if prop == nil {
		return nil
	}
	return &ResourceShapePropertyResponse{
		ResourceShapePropertyRequest: ResourceShapePropertyRequest{
			Name:               prop.Name,
			PropertyDefinition: prop.PropertyDefinition,
			Title:              prop.Title,
			Description:        prop.Description,
			Occurs:             string(prop.Occurs),
			ValueType:          prop.ValueType,
			ReadOnly:           prop.ReadOnly,
			Hidden:             prop.Hidden,
			MaxSize:            prop.MaxSize,
			AllowedValues:      prop.AllowedValues,
			DefaultValue:       prop.DefaultValue,
			TargetValueShapeID: prop.TargetValueShapeID,
		},
		InheritedFrom: prop.InheritedFrom,
		CreatedOn:     prop.CreatedOn,
		ModifiedOn:    prop.ModifiedOn,
		CreatedBy:     prop.CreatedBy,
		ModifiedBy:    prop.ModifiedBy,
	}
}

// ResourceShapePropertiesFromModel Converts a slice of model.ResourceShapeProperty to a slice of ResourceShapePropertyResponse
func ResourceShapePropertiesFromModel(props []model.ResourceShapeProperty) []ResourceShapePropertyResponse {
	if props == nil {
		return make([]ResourceShapePropertyResponse, 0)
	}
	responses := make([]ResourceShapePropertyResponse, len(props))
	for i := range props {
		prop := props[i]
		responses[i] = *ResourceShapePropertyFromModel(&prop)
	}
	return responses
}

// ResourceShapePropertiesToModel converts a slice of ResourceShapePropertyRequest to a slice of model.ResourceShapeProperty
func ResourceShapePropertiesToModel(resourceShapeID uuid.UUID, userRef model.UserReference, props []ResourceShapePropertyRequest) []model.ResourceShapeProperty {
	if props == nil {
		return nil
	}
	models := make([]model.ResourceShapeProperty, len(props))
	for i := range props {
		prop := props[i]
		models[i] = *prop.ToModel(resourceShapeID, userRef)
	}
	return models
}

type EffectiveResourceShapeResponse struct {
	Properties   []ResourceShapePropertyResponse `json:"properties"`
	WritingRules string                          `json:"writing_rules"`
}

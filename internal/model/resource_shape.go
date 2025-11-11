package model

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)

// PropertyOccurs represents the cardinality of a property (OSLC occurs)
type PropertyOccurs string

const (
	PropertyOccursExactlyOne PropertyOccurs = "EXACTLY_ONE"
	PropertyOccursOneOrMany  PropertyOccurs = "ONE_OR_MANY"
	PropertyOccursZeroOrMany PropertyOccurs = "ZERO_OR_MANY"
	PropertyOccursZeroOrOne  PropertyOccurs = "ZERO_OR_ONE"
)

// ResourceShapeProperty represents an OSLC property constraint declared on a ResourceShape
type ResourceShapeProperty struct {
	ResourceShapeID    uuid.UUID       `json:"resource_shape_id" db:"resource_shape_id"`
	Name               string          `json:"name" db:"name"`                                             // Local (short) name of the property
	PropertyDefinition string          `json:"property_definition" db:"property_definition"`               // Full URI (RDF predicate) of the property
	Title              string          `json:"title" db:"title"`                                           // Human-readable summary
	Description        string          `json:"description" db:"description"`                               // Rich-text description of the property
	Occurs             PropertyOccurs  `json:"occurs" db:"occurs"`                                         // Cardinality of the property
	ValueType          string          `json:"value_type,omitempty" db:"value_type"`                       // Literal/resource value representation
	ReadOnly           bool            `json:"read_only" db:"read_only"`                                   // Server-managed/not client-writable
	Hidden             bool            `json:"hidden" db:"hidden"`                                         // UI hint to suppress in normal displays
	MaxSize            *int            `json:"max_size,omitempty" db:"max_size"`                           // Character limit when value_type = STRING
	AllowedValues      json.RawMessage `json:"allowed_values,omitempty" db:"allowed_values"`               // JSON array of allowed literals/resources
	DefaultValue       json.RawMessage `json:"default_value,omitempty" db:"default_value"`                 // Inline default literal/resource (JSON)
	TargetValueShapeID *uuid.UUID      `json:"target_value_shape_id,omitempty" db:"target_value_shape_id"` // Referenced shape of object values
	InheritedFrom      *uuid.UUID      `json:"inherited_from,omitempty"`                                   // If this property is inherited from a parent shape, this is the ID of the parent shape
	CreatedOn          time.Time       `json:"created_on" db:"created_on"`
	ModifiedOn         time.Time       `json:"modified_on" db:"modified_on"`
	CreatedBy          UserReference   `json:"created_by" db:"created_by"`
	ModifiedBy         UserReference   `json:"modified_by" db:"modified_by"`
}

// ValidateOverride returns true if this property attribute can be overridden during inheritance
// Returns an error if the override is not allowed, nil if it is allowed
func (p ResourceShapeProperty) ValidateOverride(other ResourceShapeProperty) error {
	// If the names are different, or InheritedFrom is nil (there's no inheritance), overriding will be allowed
	if p.Name != other.Name || p.InheritedFrom == nil {
		return nil
	}
	// The value_type, property_definition, and target_value_shape_id attributes are not overridable
	if p.PropertyDefinition != other.PropertyDefinition {
		return fmt.Errorf("cannot override property_definition for property '%s'", p.Name)
	}
	if p.ValueType != other.ValueType {
		return fmt.Errorf("cannot override value_type for property '%s'", p.Name)
	}
	if p.TargetValueShapeID != nil && other.TargetValueShapeID != nil && *p.TargetValueShapeID != *other.TargetValueShapeID {
		return fmt.Errorf("cannot override target_value_shape_id for '%s'", p.Name)
	}
	// The rest of the attributes can be overridden
	return nil
}

// EffectiveResourceShape represents the union of "local" declarations on a ResourceShape *plus* everything inherited from its ancestors.
// Only the fields that are subject to inheritance live here. All other metadata (id, name, tenant, etc.) remain on the enclosing ResourceShape.
// Add new fields here as additional inheritance rules appear
type EffectiveResourceShape struct {
	// WritingRules contains the first non-empty JSON/text blob found when walking the inheritance chain from the shape itself → direct parent → … → root.
	// Contains information about how resources using this shape should have their text written, to be fed to the LLM.
	WritingRules string `json:"writing_rules"`
	// Properties contains the fully resolved property definitions with inheritance applied
	Properties []ResourceShapeProperty `json:"properties"`
}

// ResourceShape represents a class of an object, there is a relationship
// of 1..N ResourceShape to ExternalResourceShape. Other artifacts in the IQNECT
// platform tie back to a ResourceShape. A good example of this for CB would be defining
// a "Customer Requirement" ResourceShape and then having an ExternalResourceShape for each
// tracker/project that represents logically a "Customer Requirement"
type ResourceShape struct {
	ID             uuid.UUID                `json:"id" db:"id"`                                        // Unique identifier for each external resource shape
	Name           string                   `json:"name" db:"name"`                                    // The name of the ResourceShape
	TenantID       uuid.UUID                `json:"tenant_id" db:"tenant_id"`                          // Identifier for the tenant that owns this ResourceShape
	ParentID       *uuid.UUID               `json:"parent_id,omitempty" db:"parent_resource_shape_id"` // Identifier of the parent ResourceShape, if any. This is used to create a hierarchy of ResourceShapes.
	Parents        []ResourceShapeReference `json:"parents" db:"parents"`                              // Slice of ResourceShapeReference to represent the ancestry of this ResourceShape. Sorted by root to leaf in the hierarchy.
	CreatedOn      time.Time                `db:"created_on" json:"created_on"`                        // Timestamp when the ResourceShape was created
	ModifiedOn     time.Time                `db:"modified_on,omitempty" json:"modified_on,omitempty"`  // Timestamp when the ResourceShape was last modified
	CreatedBy      UserReference            `db:"created_by" json:"created_by"`                        // Identifier of the user who created the ResourceShape
	ModifiedBy     UserReference            `db:"modified_by,omitempty" json:"modified_by,omitempty"`  // Identifier of the user who last modified the ResourceShape// Local declarations (can be nil/empty)
	Title          string                   `json:"title,omitempty"        db:"title"`
	Description    string                   `json:"description,omitempty"  db:"description"`
	WritingRules   string                   `json:"writing_rules,omitempty" db:"writing_rules"`
	Properties     []ResourceShapeProperty  `json:"properties" db:"properties"` // Local property definitions (raw from DB)
	EffectiveShape EffectiveResourceShape   `json:"effective_shape" db:"-"`     // Fully resolved, inheritance-aware data
}

func (rs ResourceShape) String() string {
	return fmt.Sprintf("id: %s, name: %s, tenant_id: %s, created_on: %v, modified_on: %v, createdBy: %s, modifiedBy: %s",
		rs.ID,
		rs.Name,
		rs.TenantID,
		rs.CreatedOn,
		rs.ModifiedOn,
		rs.CreatedBy,
		rs.ModifiedBy,
	)
}

func (rs ResourceShape) Equals(o ResourceShape) bool {
	return rs.ID.String() == o.ID.String() &&
		rs.Name == o.Name &&
		rs.TenantID.String() == o.TenantID.String() &&
		rs.CreatedOn.Unix() == o.CreatedOn.Unix() &&
		rs.ModifiedOn.Unix() == o.ModifiedOn.Unix() &&
		rs.CreatedBy.ID == o.CreatedBy.ID &&
		rs.ModifiedBy.ID == o.ModifiedBy.ID
}

// ResourceShapeReference is a lightweight handle that can live in
// slice form on every ResourceShape to represent its ancestry.
type ResourceShapeReference struct {
	ID   uuid.UUID `json:"id"   db:"id"`
	Name string    `json:"name" db:"name"`
}

// ExternalResourceShape represents a type/class in an external system
// that connects back to IQNECT Resource Shape
type ExternalResourceShape struct {
	ID                    uuid.UUID     `json:"id" db:"id"`                                             // Unique identifier for each external resource shape
	SystemID              uuid.UUID     `json:"system_id" db:"system_id"`                               // Identifier of the system
	SystemResourceShapeID string        `json:"system_resource_shape_id" db:"system_resource_shape_id"` // External identifier for how the resource shape is represented in the external system
	ResourceShapeID       uuid.UUID     `json:"resource_shape_id,omitempty" db:"resource_shape_id"`     // Identifier of the IQNECT resource shape. May be null because it may be a system-specific shape
	CreatedOn             time.Time     `db:"created_on" json:"created_on"`                             // Timestamp when the ExternalResourceShape was created
	ModifiedOn            time.Time     `db:"modified_on,omitempty" json:"modified_on,omitempty"`       // Timestamp when the ExternalResourceShape was last modified
	CreatedBy             UserReference `db:"created_by" json:"created_by"`                             // Identifier of the user who created the ExternalResourceShape
	ModifiedBy            UserReference `db:"modified_by,omitempty" json:"modified_by"`                 // Identifier of the user who last modified the ExternalResourceShape
	ExternalProjectID     uuid.UUID     `db:"external_project_id" json:"external_project_id"`           // The identifier of the ExternalProject this external resource shape belongs to
}

// TransformationType represents the type of transformation to apply to a property value
type TransformationType string

const (
	TransformationOneToOne    TransformationType = "one_to_one"
	TransformationUppercase   TransformationType = "uppercase"
	TransformationLowercase   TransformationType = "lowercase"
	TransformationValueMap    TransformationType = "value_map"
	TransformationConcatenate TransformationType = "concatenate"
)

// PropertyTransformation represents the transformation rules for a property mapping
type PropertyTransformation struct {
	Type      TransformationType     `json:"type"`                // Type of transformation to apply
	Mappings  map[string]interface{} `json:"mappings,omitempty"`  // For value_map transformations: maps source values to target values
	Fields    []string               `json:"fields,omitempty"`    // For concatenate transformations: list of source fields to combine
	Separator string                 `json:"separator,omitempty"` // For concatenate transformations: separator between fields
}

// PropertyMapping represents a field-level mapping between an external system property and an IQNECT resource shape property
type PropertyMapping struct {
	ID                 uuid.UUID       `json:"id" db:"id"`                                       // Unique identifier for each property mapping
	MappingRuleID      uuid.UUID       `json:"mapping_rule_id" db:"mapping_rule_id"`             // Reference to the parent mapping rule
	SourcePropertyName string          `json:"source_property_name" db:"source_property_name"`   // Name of the property in the external system
	TargetPropertyName string          `json:"target_property_name" db:"target_property_name"`   // Name of the property in the IQNECT resource shape
	Transformation     json.RawMessage `json:"transformation" db:"transformation"`               // Transformation rules (JSON handled by pgx)
	Position           int             `json:"position" db:"position"`                           // Defines the display order of property mappings within a rule. Lower values appear first.
	CreatedOn          time.Time       `db:"created_on" json:"created_on"`                       // Timestamp when the PropertyMapping was created
	ModifiedOn         time.Time       `db:"modified_on,omitempty" json:"modified_on,omitempty"` // Timestamp when the PropertyMapping was last modified
	CreatedBy          UserReference   `db:"created_by" json:"created_by"`                       // Identifier of the user who created the PropertyMapping
	ModifiedBy         UserReference   `db:"modified_by,omitempty" json:"modified_by,omitempty"` // Identifier of the user who last modified the PropertyMapping
}

// ExternalMappingRule represents a mapping rule between an external resource shape and an IQNECT resource shape
type ExternalMappingRule struct {
	ID               uuid.UUID         `json:"id" db:"id"`                                       // Unique identifier for each external resource shape
	ResourceShapeID  uuid.UUID         `json:"resource_shape_id" db:"resource_shape_id"`         // Identifier of the IQNECT resource shape
	SystemID         uuid.UUID         `json:"system_id" db:"system_id"`                         // Identifier of the system that the rule belongs to
	Priority         int               `json:"priority" db:"priority"`                           // Priority of the mapping rule, higher number means rules are tested first
	Pattern          string            `json:"pattern" db:"pattern"`                             // The pattern to match against the external resource shape
	PropertyMappings []PropertyMapping `json:"property_mappings,omitempty" db:"-"`               // Field-level property mappings for this rule
	CreatedOn        time.Time         `db:"created_on" json:"created_on"`                       // Timestamp when the ExternalResourceShapeMappingRule was created
	ModifiedOn       time.Time         `db:"modified_on,omitempty" json:"modified_on,omitempty"` // Timestamp when the ExternalResourceShapeMappingRule was last modified
	CreatedBy        UserReference     `db:"created_by" json:"created_by"`                       // Identifier of the user who created the ExternalExternalResourceShapeMappingRuleResourceShape
	ModifiedBy       UserReference     `db:"modified_by,omitempty" json:"modified_by"`           // Identifier of the user who last modified the ExternalResourceShapeMappingRule
}

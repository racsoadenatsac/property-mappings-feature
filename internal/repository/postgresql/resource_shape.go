package postgresql

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strings"

	"iqnect.ai/api/internal/model"
	"iqnect.ai/api/internal/repository"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
)

func (r *postgresRepository) CreateResourceShape(ctx context.Context, shape *model.ResourceShape) error {
	tx, err := r.conn(ctx).Begin(ctx)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return repository.ErrCanceled
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return repository.ErrTimeout
		}
		return err
	}
	defer tx.Rollback(ctx)

	err = execute(ctx, tx, createResourceShapeSQL, pgx.NamedArgs{
		"id":                       shape.ID,
		"tenant_id":                shape.TenantID,
		"name":                     shape.Name,
		"parent_resource_shape_id": shape.ParentID,
		"title":                    shape.Title,
		"description":              shape.Description,
		"writing_rules":            shape.WritingRules,
		"created_by":               shape.CreatedBy.ID,
		"modified_by":              shape.ModifiedBy.ID,
	})

	if err != nil {
		return err
	}

	// Create all properties for the resource shape
	for _, property := range shape.Properties {
		property.ResourceShapeID = shape.ID // Ensure the resource shape ID is set
		err = execute(ctx, tx, createResourceShapePropertySQL, pgx.NamedArgs{
			"resource_shape_id":     property.ResourceShapeID,
			"name":                  property.Name,
			"property_definition":   property.PropertyDefinition,
			"title":                 property.Title,
			"description":           property.Description,
			"occurs":                property.Occurs,
			"value_type":            property.ValueType,
			"read_only":             property.ReadOnly,
			"hidden":                property.Hidden,
			"max_size":              property.MaxSize,
			"allowed_values":        property.AllowedValues,
			"default_value":         property.DefaultValue,
			"target_value_shape_id": property.TargetValueShapeID,
			"created_by":            property.CreatedBy.ID,
			"modified_by":           property.ModifiedBy.ID,
		})
		if err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}

func (r *postgresRepository) GetResourceShape(ctx context.Context, id uuid.UUID) (*model.ResourceShape, error) {
	s, err := getOne[model.ResourceShape](ctx, r.conn(ctx), getResourceShapeSQL, pgx.NamedArgs{"id": id})
	if err != nil {
		return nil, err
	}
	list := []model.ResourceShape{*s}
	if err := r.buildEffectiveShapes(ctx, list); err != nil {
		return nil, err
	}
	*s = list[0]
	return s, nil
}

func (r *postgresRepository) GetTenantResourceShapes(ctx context.Context, tenantID uuid.UUID) ([]model.ResourceShape, error) {
	shapes, err := getMany[model.ResourceShape](ctx, r.conn(ctx), getTenantResourceShapesSQL, pgx.NamedArgs{"tenant_id": tenantID})
	if err != nil {
		return nil, err
	}
	if err := r.buildEffectiveShapes(ctx, shapes); err != nil {
		return nil, err
	}
	return shapes, nil
}

func (r *postgresRepository) GetResourceShapeByName(ctx context.Context, tenantID uuid.UUID, name string) (*model.ResourceShape, error) {
	s, err := getOne[model.ResourceShape](ctx, r.conn(ctx), getResourceShapeByNameSQL, pgx.NamedArgs{"tenant_id": tenantID, "name": name})
	if err != nil {
		return nil, err
	}
	list := []model.ResourceShape{*s}
	if err := r.buildEffectiveShapes(ctx, list); err != nil {
		return nil, err
	}
	*s = list[0]
	return s, nil
}

func (r *postgresRepository) UpdateResourceShape(ctx context.Context, shape *model.ResourceShape) error {
	tx, err := r.conn(ctx).Begin(ctx)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return repository.ErrCanceled
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return repository.ErrTimeout
		}
		return err
	}
	defer tx.Rollback(ctx)

	err = execute(ctx, tx, updateResourceShapeSQL, pgx.NamedArgs{
		"id":                       shape.ID,
		"name":                     shape.Name,
		"parent_resource_shape_id": shape.ParentID,
		"title":                    shape.Title,
		"description":              shape.Description,
		"writing_rules":            shape.WritingRules,
		"modified_by":              shape.ModifiedBy.ID,
	})

	if err != nil {
		return err
	}

	keepNames := make([]string, 0, len(shape.Properties))

	// validate that the properties do not have duplicate names
	nameSet := make(map[string]struct{}, len(shape.Properties))
	for _, p := range shape.Properties {
		if _, exists := nameSet[p.Name]; exists {
			return fmt.Errorf("property names must be unique, found duplicate: '%s'", p.Name)
		}
		nameSet[p.Name] = struct{}{}
	}

	for i := range shape.Properties {
		p := &shape.Properties[i]

		p.ResourceShapeID = shape.ID
		keepNames = append(keepNames, p.Name)

		if err := execute(ctx, tx, upsertResourceShapePropertySQL, pgx.NamedArgs{
			"resource_shape_id":     p.ResourceShapeID,
			"name":                  p.Name,
			"property_definition":   p.PropertyDefinition,
			"title":                 p.Title,
			"description":           p.Description,
			"occurs":                p.Occurs,
			"value_type":            p.ValueType,
			"read_only":             p.ReadOnly,
			"hidden":                p.Hidden,
			"max_size":              p.MaxSize,
			"allowed_values":        p.AllowedValues,
			"default_value":         p.DefaultValue,
			"target_value_shape_id": p.TargetValueShapeID,
			"created_by":            p.CreatedBy.ID,
			"modified_by":           p.ModifiedBy.ID,
		}); err != nil {
			return err
		}
	}

	// Remove properties that disappeared from the payload
	if err := execute(ctx, tx, deleteObsoleteResourceShapePropertiesSQL, pgx.NamedArgs{
		"resource_shape_id": shape.ID,
		"keep_names":        keepNames,
	}); err != nil && !errors.Is(err, repository.ErrDeleteFailed) {
		return err
	}

	return tx.Commit(ctx)
}

func (r *postgresRepository) DeleteResourceShape(ctx context.Context, id uuid.UUID) error {
	tx, err := r.conn(ctx).Begin(ctx)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return repository.ErrCanceled
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return repository.ErrTimeout
		}
		return err
	}
	defer tx.Rollback(ctx)

	// Delete all properties for the resource shape first. Note that this is likely already done by the cascade delete of the resource shape
	err = execute(ctx, tx, deleteResourceShapePropertiesSQL, pgx.NamedArgs{"resource_shape_id": id})
	if err != nil && !errors.Is(err, repository.ErrDeleteFailed) {
		return err
	}

	// Delete the resource shape itself
	err = execute(ctx, tx, deleteResourceShapeSQL, pgx.NamedArgs{"id": id})
	if err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// buildEffectiveShapes populates EffectiveShape for every ResourceShape in the slice.
// Inheritance algorithm:
//
// - Writing rules:
//   - Each shape stores *raw* rules in ResourceShape.WritingRules.
//   - The special token {{InheritedRules}} (implicit if the string is empty) is replaced by the fully-resolved rules coming from its parent chain.
//   - A shape that omits the token **overwrites** its ancestry.
//   - Concatenation / prefix / postfix is achieved by surrounding the token with extra text, e.g. "## Header\n\n{{InheritedRules}}\n\n## Footer".
func (r *postgresRepository) buildEffectiveShapes(
	ctx context.Context,
	shapes []model.ResourceShape,
) error {

	if len(shapes) == 0 {
		return nil
	}

	// 1. Collect local effective shapes for each shape
	memo := make(map[uuid.UUID]model.EffectiveResourceShape, len(shapes))
	for i := range shapes {
		memo[shapes[i].ID] = model.EffectiveResourceShape{
			WritingRules: shapes[i].WritingRules,
			Properties:   shapes[i].Properties, // Start with local properties
		}
	}

	// 2. Collect ancestor IDs that are NOT in memo yet
	var missing []uuid.UUID
	seen := make(map[uuid.UUID]struct{}, len(memo))
	for id := range memo {
		seen[id] = struct{}{}
	}

	for _, s := range shapes {
		for _, p := range s.Parents { // root→…→parent
			if _, ok := seen[p.ID]; !ok {
				missing = append(missing, p.ID)
				seen[p.ID] = struct{}{}
			}
		}
	}

	// 3. Batch-fetch details for those ancestors (including their properties)
	if len(missing) > 0 {
		type minimalWithProperties struct {
			ID           uuid.UUID                     `db:"id"`
			WritingRules string                        `db:"writing_rules"`
			Properties   []model.ResourceShapeProperty `db:"properties"`
		}
		rows, err := getMany[minimalWithProperties](ctx, r.conn(ctx), getMinimalResourceShapeSQL, pgx.NamedArgs{"ids": missing})
		if err != nil {
			return err
		}
		for _, m := range rows {
			memo[m.ID] = model.EffectiveResourceShape{
				WritingRules: m.WritingRules,
				Properties:   m.Properties,
			}
		}
	}
	const inheritToken = "{{InheritedRules}}"

	// 4. Resolve inheritance: local → direct parent → … → root
	// Handle writing_rules and properties inheritance
	for i := range shapes {
		effectiveWritingRules := "" // start with nothing

		// Walk the chain root → … → direct parent
		for _, anc := range shapes[i].Parents {
			raw := memo[anc.ID]
			effectiveWritingRules = strings.ReplaceAll(raw.WritingRules, inheritToken, effectiveWritingRules)
		}

		// Finally apply the shape’s own local rules
		raw := shapes[i].WritingRules
		effectiveWritingRules = strings.ReplaceAll(raw, inheritToken, effectiveWritingRules)

		shapes[i].EffectiveShape.WritingRules = effectiveWritingRules

		// Properties Inheritance
		effectiveProperties := make(map[string]model.ResourceShapeProperty)

		// Walk the chain root → … → direct parent
		for _, anc := range shapes[i].Parents {
			ancestorProps := memo[anc.ID].Properties
			for _, prop := range ancestorProps {
				prop.InheritedFrom = &anc.ID
				effectiveProperties[prop.Name] = prop
			}
		}

		// Apply local properties (can override inherited ones by name)
		for _, localProp := range shapes[i].Properties {
			if existingProp, exists := effectiveProperties[localProp.Name]; exists {
				err := existingProp.ValidateOverride(localProp)
				localProp.InheritedFrom = existingProp.InheritedFrom // Keep the inherited reference
				if err != nil {
					return fmt.Errorf("property %s: cannot apply override: %w", localProp.Name, err)
				}
			}
			effectiveProperties[localProp.Name] = localProp
		}

		// Convert map back to slice and sort by property name for deterministic order
		var finalProperties []model.ResourceShapeProperty
		for _, prop := range effectiveProperties {
			finalProperties = append(finalProperties, prop)
		}
		// Sort by property name
		sort.Slice(finalProperties, func(i, j int) bool {
			return finalProperties[i].Name < finalProperties[j].Name
		})

		shapes[i].EffectiveShape.Properties = finalProperties
	}

	return nil
}

func (r *postgresRepository) CreateExternalResourceShape(ctx context.Context, shape *model.ExternalResourceShape) error {
	return execute(ctx, r.conn(ctx), createExternalResourceShapeSQL, pgx.NamedArgs{
		"id":                       shape.ID,
		"system_id":                shape.SystemID,
		"system_resource_shape_id": shape.SystemResourceShapeID,
		"resource_shape_id":        shape.ResourceShapeID,
		"created_by":               shape.CreatedBy.ID,
		"modified_by":              shape.ModifiedBy.ID,
		"external_project_id":      shape.ExternalProjectID,
	})
}

func (r *postgresRepository) GetExternalResourceShapeByExternalID(ctx context.Context, systemID uuid.UUID, systemShapeID string) (*model.ExternalResourceShape, error) {
	return getOne[model.ExternalResourceShape](ctx, r.conn(ctx), getExternalResourceShapeByExternalIDSQL, pgx.NamedArgs{
		"system_id":                systemID,
		"system_resource_shape_id": systemShapeID,
	})
}

func (r *postgresRepository) GetExternalResourceShape(ctx context.Context, id uuid.UUID) (*model.ExternalResourceShape, error) {
	return getOne[model.ExternalResourceShape](ctx, r.conn(ctx), getExternalResourceShapeSQL, pgx.NamedArgs{
		"id": id,
	})
}

func (r *postgresRepository) DeleteExternalResourceShape(ctx context.Context, id uuid.UUID) error {
	return execute(ctx, r.conn(ctx), deleteExternalResourceShapeSQL, pgx.NamedArgs{"id": id})
}

func (r *postgresRepository) UpdateExternalResourceShape(ctx context.Context, shape *model.ExternalResourceShape) error {
	return execute(ctx, r.conn(ctx), updateExternalResourceShapeSQL, pgx.NamedArgs{
		"id":                       shape.ID,
		"system_id":                shape.SystemID,
		"system_resource_shape_id": shape.SystemResourceShapeID,
		"resource_shape_id":        shape.ResourceShapeID,
		"modified_by":              shape.ModifiedBy.ID,
		"external_project_id":      shape.ExternalProjectID,
	})
}

func (r *postgresRepository) CreateExternalMappingRule(ctx context.Context, rule *model.ExternalMappingRule) error {
	tx, err := r.conn(ctx).Begin(ctx)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return repository.ErrCanceled
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return repository.ErrTimeout
		}
		return err
	}
	defer tx.Rollback(ctx)

	// Create the mapping rule
	err = execute(ctx, tx, createExternalResourceShapeMappingRuleSQL, pgx.NamedArgs{
		"id":                rule.ID,
		"resource_shape_id": rule.ResourceShapeID,
		"system_id":         rule.SystemID,
		"priority":          rule.Priority,
		"pattern":           rule.Pattern,
		"created_by":        rule.CreatedBy.ID,
		"modified_by":       rule.ModifiedBy.ID,
	})
	if err != nil {
		return err
	}

	// Create property mappings if any
	if len(rule.PropertyMappings) > 0 {
		if err := r.createPropertyMappings(ctx, tx, rule.PropertyMappings); err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}
func (r *postgresRepository) GetExternalMappingRule(ctx context.Context, id uuid.UUID) (*model.ExternalMappingRule, error) {
	rule, err := getOne[model.ExternalMappingRule](ctx, r.conn(ctx), getExternalResourceShapeMappingRuleSQL, pgx.NamedArgs{"id": id})
	if err != nil {
		return nil, err
	}

	// Load property mappings for this rule
	rule.PropertyMappings, err = r.getPropertyMappingsByMappingRuleID(ctx, rule.ID)
	if err != nil {
		return nil, err
	}

	return rule, nil
}
func (r *postgresRepository) GetExternalMappingRulesBySystemID(ctx context.Context, systemID uuid.UUID) ([]model.ExternalMappingRule, error) {
	rules, err := getMany[model.ExternalMappingRule](ctx, r.conn(ctx), getExternalResourceShapeMappingRulesBySystemIDSQL, pgx.NamedArgs{"system_id": systemID})
	if err != nil {
		return nil, err
	}

	// Load property mappings for each rule
	for i := range rules {
		rules[i].PropertyMappings, err = r.getPropertyMappingsByMappingRuleID(ctx, rules[i].ID)
		if err != nil {
			return nil, err
		}
	}

	return rules, nil
}
func (r *postgresRepository) GetExternalMappingRulesByResourceShapeID(ctx context.Context, resourceShapeID uuid.UUID) ([]model.ExternalMappingRule, error) {
	rules, err := getMany[model.ExternalMappingRule](ctx, r.conn(ctx), getExternalResourceShapeMappingRulesByResourceShapeIDSQL, pgx.NamedArgs{"resource_shape_id": resourceShapeID})
	if err != nil {
		return nil, err
	}

	// Load property mappings for each rule
	for i := range rules {
		rules[i].PropertyMappings, err = r.getPropertyMappingsByMappingRuleID(ctx, rules[i].ID)
		if err != nil {
			return nil, err
		}
	}

	return rules, nil
}
func (r *postgresRepository) GetExternalMappingRulesBySystemIDResourceShapeID(ctx context.Context, systemID uuid.UUID, resourceShapeID uuid.UUID) ([]model.ExternalMappingRule, error) {
	rules, err := getMany[model.ExternalMappingRule](ctx, r.conn(ctx), getExternalResourceShapeMappingRulesBySystemIDResourceShapeIDSQL, pgx.NamedArgs{"system_id": systemID, "resource_shape_id": resourceShapeID})
	if err != nil {
		return nil, err
	}

	// Load property mappings for each rule
	for i := range rules {
		rules[i].PropertyMappings, err = r.getPropertyMappingsByMappingRuleID(ctx, rules[i].ID)
		if err != nil {
			return nil, err
		}
	}

	return rules, nil
}
func (r *postgresRepository) UpdateExternalMappingRule(ctx context.Context, rule *model.ExternalMappingRule) error {
	tx, err := r.conn(ctx).Begin(ctx)
	if err != nil {
		if errors.Is(err, context.Canceled) {
			return repository.ErrCanceled
		}
		if errors.Is(err, context.DeadlineExceeded) {
			return repository.ErrTimeout
		}
		return err
	}
	defer tx.Rollback(ctx)

	// Update the mapping rule
	err = execute(ctx, tx, updateExternalResourceShapeMappingRuleSQL, pgx.NamedArgs{
		"id":                rule.ID,
		"resource_shape_id": rule.ResourceShapeID,
		"system_id":         rule.SystemID,
		"priority":          rule.Priority,
		"pattern":           rule.Pattern,
		"modified_by":       rule.ModifiedBy.ID,
	})
	if err != nil {
		return err
	}

	// Delete existing property mappings
	if err := r.deletePropertyMappingsByMappingRuleID(ctx, tx, rule.ID); err != nil {
		return err
	}

	// Create new property mappings if any
	if len(rule.PropertyMappings) > 0 {
		if err := r.createPropertyMappings(ctx, tx, rule.PropertyMappings); err != nil {
			return err
		}
	}

	return tx.Commit(ctx)
}
func (r *postgresRepository) DeleteExternalMappingRule(ctx context.Context, id uuid.UUID) error {
	return execute(ctx, r.conn(ctx), deleteExternalResourceShapeMappingRuleSQL, pgx.NamedArgs{"id": id})
}

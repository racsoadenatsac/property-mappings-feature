package postgresql

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"iqnect.ai/api/internal/model"
	"iqnect.ai/api/internal/repository"
)

// createPropertyMappings creates multiple property mappings within an existing transaction
// This is an internal helper method used by ExternalMappingRule CRUD operations
func (r *postgresRepository) createPropertyMappings(ctx context.Context, conn PGXQuerier, mappings []model.PropertyMapping) error {
	if len(mappings) == 0 {
		return nil
	}

	for i := range mappings {
		if err := execute(ctx, conn, createPropertyMappingSQL, pgx.NamedArgs{
			"id":                   mappings[i].ID,
			"mapping_rule_id":      mappings[i].MappingRuleID,
			"source_property_name": mappings[i].SourcePropertyName,
			"target_property_name": mappings[i].TargetPropertyName,
			"transformation":       mappings[i].Transformation,
			"position":             mappings[i].Position,
			"created_by":           mappings[i].CreatedBy.ID,
			"modified_by":          mappings[i].ModifiedBy.ID,
		}); err != nil {
			return err
		}
	}

	return nil
}

// CreatePropertyMapping creates a new property mapping
func (r *postgresRepository) CreatePropertyMapping(ctx context.Context, mapping *model.PropertyMapping) error {
	return execute(ctx, r.conn(ctx), createPropertyMappingSQL, pgx.NamedArgs{
		"id":                   mapping.ID,
		"mapping_rule_id":      mapping.MappingRuleID,
		"source_property_name": mapping.SourcePropertyName,
		"target_property_name": mapping.TargetPropertyName,
		"transformation":       mapping.Transformation,
		"position":             mapping.Position,
		"created_by":           mapping.CreatedBy.ID,
		"modified_by":          mapping.ModifiedBy.ID,
	})
}

// CreatePropertyMappings creates multiple property mappings in a single transaction
func (r *postgresRepository) CreatePropertyMappings(ctx context.Context, mappings []model.PropertyMapping) error {
	if len(mappings) == 0 {
		return nil
	}

	tx, err := r.conn(ctx).Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)

	if err := r.createPropertyMappings(ctx, tx, mappings); err != nil {
		return err
	}

	return tx.Commit(ctx)
}

// GetPropertyMapping retrieves a property mapping by its ID
func (r *postgresRepository) GetPropertyMapping(ctx context.Context, id uuid.UUID) (*model.PropertyMapping, error) {
	return getOne[model.PropertyMapping](ctx, r.conn(ctx), getPropertyMappingSQL, pgx.NamedArgs{"id": id})
}

// getPropertyMappingsByMappingRuleID retrieves all property mappings for a given mapping rule
// This is an internal helper method used by ExternalMappingRule CRUD operations
func (r *postgresRepository) getPropertyMappingsByMappingRuleID(ctx context.Context, mappingRuleID uuid.UUID) ([]model.PropertyMapping, error) {
	mappings, err := getMany[model.PropertyMapping](ctx, r.conn(ctx), getPropertyMappingsByMappingRuleIDSQL, pgx.NamedArgs{"mapping_rule_id": mappingRuleID})
	if err != nil {
		return nil, err
	}
	if mappings == nil {
		return []model.PropertyMapping{}, nil
	}
	return mappings, nil
}

// GetPropertyMappingsByMappingRuleID retrieves all property mappings for a given mapping rule
func (r *postgresRepository) GetPropertyMappingsByMappingRuleID(ctx context.Context, mappingRuleID uuid.UUID) ([]model.PropertyMapping, error) {
	mappings, err := getMany[model.PropertyMapping](ctx, r.conn(ctx), getPropertyMappingsByMappingRuleIDSQL, pgx.NamedArgs{"mapping_rule_id": mappingRuleID})
	if err != nil {
		return nil, err
	}
	if mappings == nil {
		return []model.PropertyMapping{}, nil
	}
	return mappings, nil
}

// UpdatePropertyMapping updates an existing property mapping
func (r *postgresRepository) UpdatePropertyMapping(ctx context.Context, mapping *model.PropertyMapping) error {
	return execute(ctx, r.conn(ctx), updatePropertyMappingSQL, pgx.NamedArgs{
		"id":                   mapping.ID,
		"source_property_name": mapping.SourcePropertyName,
		"target_property_name": mapping.TargetPropertyName,
		"transformation":       mapping.Transformation,
		"position":             mapping.Position,
		"modified_by":          mapping.ModifiedBy.ID,
	})
}

// DeletePropertyMapping deletes a property mapping by its ID
func (r *postgresRepository) DeletePropertyMapping(ctx context.Context, id uuid.UUID) error {
	return execute(ctx, r.conn(ctx), deletePropertyMappingSQL, pgx.NamedArgs{"id": id})
}

// deletePropertyMappingsByMappingRuleID deletes all property mappings for a given mapping rule within an existing transaction
// This is an internal helper method used by ExternalMappingRule CRUD operations
func (r *postgresRepository) deletePropertyMappingsByMappingRuleID(ctx context.Context, conn PGXQuerier, mappingRuleID uuid.UUID) error {
	err := execute(ctx, conn, deletePropertyMappingsByMappingRuleIDSQL, pgx.NamedArgs{"mapping_rule_id": mappingRuleID})
	if err != nil && !errors.Is(err, repository.ErrDeleteFailed) {
		return err
	}
	return nil
}

// DeletePropertyMappingsByMappingRuleID deletes all property mappings for a given mapping rule
func (r *postgresRepository) DeletePropertyMappingsByMappingRuleID(ctx context.Context, mappingRuleID uuid.UUID) error {
	return execute(ctx, r.conn(ctx), deletePropertyMappingsByMappingRuleIDSQL, pgx.NamedArgs{"mapping_rule_id": mappingRuleID})
}

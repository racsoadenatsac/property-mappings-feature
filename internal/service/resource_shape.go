package service

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"iqnect.ai/api/internal/model"

	"github.com/google/uuid"
	"iqnect.ai/api/internal"
	"iqnect.ai/api/internal/authz"
	"iqnect.ai/api/internal/mergeutil"
	r "iqnect.ai/api/internal/repository"
	"iqnect.ai/api/internal/service/dto"
)

type ResourceShapeService struct {
	repo r.EntitiesRepository
}

func NewResourceShapeService(repo r.EntitiesRepository) *ResourceShapeService {
	return &ResourceShapeService{
		repo: repo,
	}
}

// Resource Shape CRUD
func (s *ResourceShapeService) CreateResourceShape(ctx context.Context, shape *dto.ResourceShapeCreateRequest) (*dto.ResourceShapeResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	// Make sure the user has the appropriate permissions
	if err := principal.AssertCanDoAction(authz.EntityCreate, authz.Entity{
		Type:     authz.ResourceShapeEntity,
		TenantID: principal.TenantID,
	}, logger); err != nil {
		return nil, err
	}

	// create the shape
	userRef := model.UserReference{ID: principal.UserID}
	shapeID := uuid.New()
	repoResourceShape := &model.ResourceShape{
		ID:           shapeID,
		TenantID:     principal.TenantID,
		Name:         shape.Name,
		ParentID:     shape.ParentID,
		Title:        shape.Title,
		Description:  shape.Description,
		WritingRules: shape.WritingRules,
		Properties:   dto.ResourceShapePropertiesToModel(shapeID, userRef, shape.Properties),
		CreatedBy:    userRef,
		CreatedOn:    time.Now(),
		ModifiedBy:   userRef,
		ModifiedOn:   time.Now(),
	}

	err := s.repo.WithinTransaction(ctx, func(txCtx context.Context) error {
		// Create the resource shape in the transaction
		if err := s.repo.CreateResourceShape(txCtx, repoResourceShape); err != nil {
			logger.Error("error creating resource shape", "error", err)
			return err
		}
		// Grant permissions for the created resource shape
		authActions, err := s.repo.CreateAndGetAuthorizedActions(txCtx, model.NewManageAuthorizedActionCreateDTO(
			repoResourceShape.TenantID.String(), principal.UserID, authz.ResourceShapeEntity, repoResourceShape.ID.String()))

		if err != nil {
			logger.Error("error creating and granting permissions for resource shape", "error", err)
			return err
		}
		principal.UpdateAuthorizedActions(authActions)
		// If everything is successful, return nil to commit the transaction
		return nil
	})
	if err != nil {
		logger.Error("error committing transaction for resource shape creation", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "error committing transaction for resource shape creation", err)
	}

	return s.GetResourceShape(ctx, repoResourceShape.ID)
}

func (s *ResourceShapeService) GetResourceShape(ctx context.Context, id uuid.UUID) (*dto.ResourceShapeResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	// Make sure the user has the appropriate permissions
	if err := principal.AssertCanDoAction(authz.EntityRead, authz.Entity{
		Type:     authz.ResourceShapeEntity,
		TenantID: principal.TenantID,
		ID:       id.String(),
	}, logger); err != nil {
		return nil, err
	}

	// get the shape
	shape, err := s.repo.GetResourceShape(ctx, id)
	if err != nil {
		logger.Error("error getting resource shape", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "error getting resource shape", err)
	}

	return toServiceResourceShape(shape), nil

}

func (s *ResourceShapeService) GetTenantResourceShapes(ctx context.Context) ([]dto.ResourceShapeResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	// get all resource shapes for the tenant
	shapes, err := s.repo.GetTenantResourceShapes(ctx, principal.TenantID)
	if err != nil {
		logger.Error("error getting tenant resource shapes", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "error getting tenant resource shapes", err)
	}

	respShapes := toArrayServiceResourceShapes(principal, logger, shapes)

	return respShapes, nil
}

func toServiceResourceShape(shape *model.ResourceShape) *dto.ResourceShapeResponse {
	if shape == nil {
		return nil
	}

	return &dto.ResourceShapeResponse{
		ID:           shape.ID,
		Name:         shape.Name,
		CreatedBy:    shape.CreatedBy,
		CreatedOn:    shape.CreatedOn,
		ModifiedBy:   shape.ModifiedBy,
		ModifiedOn:   shape.ModifiedOn,
		Parents:      shape.Parents,
		Title:        shape.Title,
		Description:  shape.Description,
		WritingRules: shape.WritingRules,
		Properties:   dto.ResourceShapePropertiesFromModel(shape.Properties),
		EffectiveShape: dto.EffectiveResourceShapeResponse{
			Properties:   dto.ResourceShapePropertiesFromModel(shape.EffectiveShape.Properties),
			WritingRules: shape.EffectiveShape.WritingRules,
		},
	}
}

func toArrayServiceResourceShapes(principal *dto.Principal, logger *slog.Logger, shapes []model.ResourceShape) []dto.ResourceShapeResponse {
	respShapes := make([]dto.ResourceShapeResponse, 0, len(shapes))
	for _, shape := range shapes {
		// Only return the shapes that the user has access to
		if err := principal.AssertCanDoAction(authz.EntityRead, authz.Entity{
			Type:     authz.ResourceShapeEntity,
			ID:       shape.ID.String(),
			TenantID: principal.TenantID,
		}, logger); err != nil {
			continue // skip this shape
		}

		mapShape := toServiceResourceShape(&shape)
		respShapes = append(respShapes, *mapShape)
	}
	return respShapes
}

func (s *ResourceShapeService) UpdateResourceShape(ctx context.Context, shapeId uuid.UUID, shape *dto.ResourceShapeUpdateRequest) (*dto.ResourceShapeResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	existingShape, err := s.repo.GetResourceShape(ctx, shapeId)
	if err != nil {
		if errors.Is(err, r.ErrNotExist) {
			return nil, dto.Error404NotFound("Entity not found")
		}
		logger.Error("failed to retrieve entity", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to retrieve entity", err)
	}

	// Make sure the user has the appropriate permissions
	if err := principal.AssertCanDoAction(authz.EntityUpdate, authz.Entity{
		Type:     authz.ResourceShapeEntity,
		TenantID: existingShape.TenantID,
		ID:       shapeId.String(),
	}, logger); err != nil {
		return nil, err
	}

	if err := mergeutil.ApplyPatch(existingShape, struct {
		Name         *string `json:"name,omitempty"`
		Title        *string `json:"title,omitempty"`
		Description  *string `json:"description,omitempty"`
		WritingRules *string `json:"writing_rules,omitempty"`
	}{
		Name:         shape.Name,
		Title:        shape.Title,
		Description:  shape.Description,
		WritingRules: shape.WritingRules,
	}); err != nil {
		logger.Error("failed to apply resource shape patch", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorParserType, "failed to update resource shape", err)
	}

	// If the parent ID is provided, update it
	if shape.ParentIDProvided() {
		existingShape.ParentID = shape.ParentID
	} else {
		// if the parent ID is not provided, then just keep the existing parent
	}
	if shape.Properties != nil {
		userRef := model.UserReference{ID: principal.UserID}
		newProperties := dto.ResourceShapePropertiesToModel(shapeId, userRef, shape.Properties)
		// Validate that all the properties are valid, and we are not trying to override a property field that is not allowed to be overridden
		for _, newProp := range newProperties {
			// Search in the existing properties for the same name
			for _, existingProp := range existingShape.EffectiveShape.Properties {
				if existingProp.Name == newProp.Name {
					err := existingProp.ValidateOverride(newProp)
					if err != nil {
						return nil, dto.Error400BadRequest(dto.ErrorValidationType, "invalid property override", err)
					}
				}
			}
		}
		// If we have gotten here, then all the properties are valid, so we can update them
		existingShape.Properties = newProperties
	}

	existingShape.ModifiedBy = model.UserReference{ID: principal.UserID}
	existingShape.ModifiedOn = time.Now()

	// update the shape
	if err := s.repo.UpdateResourceShape(ctx, existingShape); err != nil {
		logger.Error("error updating resource shape", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "error updating resource shape", err)
	}

	return s.GetResourceShape(ctx, shapeId)
}

func (s *ResourceShapeService) DeleteResourceShape(ctx context.Context, id uuid.UUID) dto.ProblemError {
	logger := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	shape, err := s.repo.GetResourceShape(ctx, id)
	if err != nil {
		if errors.Is(err, r.ErrNotExist) {
			return dto.Error404NotFound("Entity not found")
		}
		logger.Error("failed to retrieve entity", "error", err)
		return dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to retrieve entity", err)
	}

	// Make sure the user has the appropriate permissions
	if err := principal.AssertCanDoAction(authz.EntityDelete, authz.Entity{
		Type:     authz.ResourceShapeEntity,
		ID:       id.String(),
		TenantID: shape.TenantID,
	}, logger); err != nil {
		return dto.Error404NotFound("resource shape not found")
	}

	// delete the shape
	if err := s.repo.DeleteResourceShape(ctx, id); err != nil {
		logger.Error("error deleting resource shape", "error", err)
		return dto.Error500InternalServerError(dto.ErrorDatabaseType, "error deleting resource shape", err)
	}

	return nil
}

// convertPropertyMappingsToModel converts DTO property mappings to model property mappings
func convertPropertyMappingsToModel(dtoMappings []dto.PropertyMappingRequest, ruleID uuid.UUID, userRef model.UserReference) []model.PropertyMapping {
	if dtoMappings == nil {
		return nil
	}

	mappings := make([]model.PropertyMapping, len(dtoMappings))
	now := time.Now()

	for i, pmReq := range dtoMappings {
		pmID := uuid.New()
		if pmReq.ID != nil {
			pmID = *pmReq.ID
		}
		mappings[i] = model.PropertyMapping{
			ID:                 pmID,
			MappingRuleID:      ruleID,
			SourcePropertyName: pmReq.SourcePropertyName,
			TargetPropertyName: pmReq.TargetPropertyName,
			Transformation:     pmReq.Transformation,
			Position:           i,
			CreatedBy:          userRef,
			CreatedOn:          now,
			ModifiedBy:         userRef,
			ModifiedOn:         now,
		}
	}

	return mappings
}

// External Mapping Rule CRUD
func (s *ResourceShapeService) CreateExternalMappingRule(ctx context.Context, rule *dto.ResourceShapeExternalMappingRuleCreateRequest) (*dto.ResourceShapeExternalMappingRuleResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	// Make sure the user has the appropriate permissions
	if err := principal.AssertCanDoAction(authz.EntityCreate, authz.Entity{
		Type:     authz.ResourceShapeExternalMapping,
		TenantID: principal.TenantID,
	}, logger); err != nil {
		return nil, err
	}

	// Validate that target property names exist in the resource shape
	if len(rule.PropertyMappings) > 0 {
		// Check for duplicate source property names
		seenSourceProperties := make(map[string]bool)
		for _, pm := range rule.PropertyMappings {
			if seenSourceProperties[pm.SourcePropertyName] {
				return nil, dto.Error400BadRequest(dto.ErrorValidationType,
					"duplicate source property name",
					errors.New("source_property_name '"+pm.SourcePropertyName+"' appears multiple times in the same rule"))
			}
			seenSourceProperties[pm.SourcePropertyName] = true
		}

		resourceShape, err := s.repo.GetResourceShape(ctx, rule.ResourceShapeID)
		if err != nil {
			logger.Error("error getting resource shape for validation", "error", err)
			return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "error getting resource shape for validation", err)
		}

		// Build a set of valid property names from the resource shape
		validPropertyNames := make(map[string]bool)
		for _, prop := range resourceShape.EffectiveShape.Properties {
			validPropertyNames[prop.Name] = true
		}

		// Validate each target property name
		for _, pm := range rule.PropertyMappings {
			if !validPropertyNames[pm.TargetPropertyName] {
				return nil, dto.Error400BadRequest(dto.ErrorValidationType,
					"invalid target property name",
					errors.New("target_property_name '"+pm.TargetPropertyName+"' does not exist in resource shape"))
			}
		}
	}

	// create the rule
	ruleID := uuid.New()
	userRef := model.UserReference{ID: principal.UserID}
	repoExternalMappingRule := &model.ExternalMappingRule{
		ID:               ruleID,
		ResourceShapeID:  rule.ResourceShapeID,
		SystemID:         rule.SystemID,
		Priority:         rule.Priority,
		Pattern:          rule.Pattern,
		PropertyMappings: convertPropertyMappingsToModel(rule.PropertyMappings, ruleID, userRef),
		CreatedBy:        userRef,
		CreatedOn:        time.Now(),
		ModifiedBy:       userRef,
		ModifiedOn:       time.Now(),
	}
	logger.Info("creating resource shape external mapping rule", "rule", repoExternalMappingRule)

	err := s.repo.WithinTransaction(ctx, func(txCtx context.Context) error {
		// Create the external mapping rule (repository handles property mappings automatically)
		if err := s.repo.CreateExternalMappingRule(txCtx, repoExternalMappingRule); err != nil {
			logger.Error("error creating resource shape external mapping rule in transaction", "error", err)
			return err
		}

		// Grant permissions for the created external mapping rule
		authActions, err := s.repo.CreateAndGetAuthorizedActions(txCtx, model.NewManageAuthorizedActionCreateDTO(
			principal.TenantID.String(), principal.UserID, authz.ResourceShapeExternalMapping, repoExternalMappingRule.ID.String()))
		if err != nil {
			logger.Error("error creating and granting permissions for resource shape external mapping rule", "error", err)
			return err
		}
		principal.UpdateAuthorizedActions(authActions)
		// If everything is successful, return nil to commit the transaction
		return nil
	})
	if err != nil {
		logger.Error("error committing transaction for resource shape external mapping rule creation", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "error committing transaction for resource shape external mapping rule creation", err)
	}

	return s.GetExternalMappingRule(ctx, &repoExternalMappingRule.ID)
}

func (s *ResourceShapeService) GetExternalMappingRule(ctx context.Context, mappingRuleId *uuid.UUID) (*dto.ResourceShapeExternalMappingRuleResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	// Make sure the user has the appropriate permissions
	if err := principal.AssertCanDoAction(authz.EntityRead, authz.Entity{
		Type:     authz.ResourceShapeEntity,
		TenantID: principal.TenantID,
	}, logger); err != nil {
		return nil, dto.Error404NotFound("resource shape external mapping not found")
	}

	if mappingRuleId != nil && *mappingRuleId != uuid.Nil {
		rule, err := s.repo.GetExternalMappingRule(ctx, *mappingRuleId)
		if err != nil {
			if errors.Is(err, r.ErrNotExist) {
				return nil, dto.Error404NotFound("Entity not found")
			}
			logger.Error("error getting resource shape external mapping rule", "error", err)
			return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "error getting resource shape external mapping rule", err)
		}

		// Repository automatically loads property mappings
		return toSingleServiceExternalMappingRule(rule), nil
	}

	// If we have gotten here, the request was invalid
	return nil, dto.Error400BadRequest(dto.ErrorValidationType, "invalid request")
}

func (s *ResourceShapeService) SearchExternalMappingRules(ctx context.Context, r *dto.ExternalMappingRuleFilter) ([]dto.ResourceShapeExternalMappingRuleResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	if r.ID != uuid.Nil {
		// get the rule by ID
		repoExternalMappingRule, err := s.GetExternalMappingRule(ctx, &r.ID)
		if err != nil {
			return nil, err
		}

		return []dto.ResourceShapeExternalMappingRuleResponse{*repoExternalMappingRule}, nil

	} else if r.SystemID != uuid.Nil && r.ResourceShapeID != uuid.Nil {
		// get the rules by system ID and resource shape ID
		return getExternalMappingRulesBySystemIdResourceShapeId(ctx, logger, principal, s, r.SystemID, r.ResourceShapeID)
	} else if r.SystemID != uuid.Nil {
		// get the rules for the system
		return getExternalMappingRulesBySystemId(ctx, logger, principal, s, r.SystemID)
	} else if r.ResourceShapeID != uuid.Nil {
		// get the rules for the resource shape
		return getExternalMappingRulesByResourceShapeId(ctx, logger, principal, s, r.ResourceShapeID)
	}

	return nil, nil
}

func getExternalMappingRulesBySystemIdResourceShapeId(ctx context.Context, logger *slog.Logger, principal *dto.Principal, s *ResourceShapeService, systemId uuid.UUID, resourceShapeId uuid.UUID) ([]dto.ResourceShapeExternalMappingRuleResponse, dto.ProblemError) {
	// Make sure the user has the appropriate permissions
	if err := principal.AssertCanDoAction(authz.EntityRead, authz.Entity{
		Type:     authz.ResourceShapeEntity,
		ID:       resourceShapeId.String(),
		TenantID: principal.TenantID,
	}, logger); err != nil {
		return nil, err
	}

	// get the repoExternalMappingRules for the system and resource shape
	// Repository automatically loads property mappings
	repoExternalMappingRules, err := s.repo.GetExternalMappingRulesBySystemIDResourceShapeID(ctx, systemId, resourceShapeId)
	if err != nil {
		logger.Error("error getting external resource shape mapping rules", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "error getting external resource shape mapping rules", err)
	}

	return toArrayServiceExternalMappingRules(principal, logger, repoExternalMappingRules), nil
}

func getExternalMappingRulesBySystemId(ctx context.Context, logger *slog.Logger, principal *dto.Principal, s *ResourceShapeService, systemId uuid.UUID) ([]dto.ResourceShapeExternalMappingRuleResponse, dto.ProblemError) {
	// Repository automatically loads property mappings
	rules, err := s.repo.GetExternalMappingRulesBySystemID(ctx, systemId)
	if err != nil {
		logger.Error("error getting external resource shape mapping rules", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "error getting external resource shape mapping rules", err)
	}

	return toArrayServiceExternalMappingRules(principal, logger, rules), nil
}

func getExternalMappingRulesByResourceShapeId(ctx context.Context, logger *slog.Logger, principal *dto.Principal, s *ResourceShapeService, resourceShapeId uuid.UUID) ([]dto.ResourceShapeExternalMappingRuleResponse, dto.ProblemError) {
	// Make sure the user has the appropriate permissions
	if err := principal.AssertCanDoAction(authz.EntityRead, authz.Entity{
		Type:     authz.ResourceShapeEntity,
		ID:       resourceShapeId.String(),
		TenantID: principal.TenantID,
	}, logger); err != nil {
		return nil, err
	}

	// Repository automatically loads property mappings
	rules, err := s.repo.GetExternalMappingRulesByResourceShapeID(ctx, resourceShapeId)
	if err != nil {
		logger.Error("error getting external resource shape mapping rules", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "error getting external resource shape mapping rules", err)
	}

	return toArrayServiceExternalMappingRules(principal, logger, rules), nil
}

func toArrayServiceExternalMappingRules(principal *dto.Principal, logger *slog.Logger, rules []model.ExternalMappingRule) []dto.ResourceShapeExternalMappingRuleResponse {
	respRules := make([]dto.ResourceShapeExternalMappingRuleResponse, 0, len(rules))
	for _, rule := range rules {
		// Only return the rules that the user has access to
		if err := principal.AssertCanDoAction(authz.EntityRead, authz.Entity{
			Type:     authz.ResourceShapeExternalMapping,
			ID:       rule.ID.String(),
			TenantID: principal.TenantID,
		}, logger); err != nil {
			continue // skip this rule
		}

		mapRule := toSingleServiceExternalMappingRule(&rule)
		respRules = append(respRules, *mapRule)
	}
	return respRules
}

func toSingleServiceExternalMappingRule(rule *model.ExternalMappingRule) *dto.ResourceShapeExternalMappingRuleResponse {
	if rule == nil {
		return nil
	}

	// Convert property mappings to response DTOs
	// Always initialize as empty slice (never nil) for consistent JSON serialization
	propertyMappings := make([]dto.PropertyMappingResponse, 0, len(rule.PropertyMappings))
	for _, pm := range rule.PropertyMappings {
		propertyMappings = append(propertyMappings, dto.PropertyMappingResponse{
			ID:                 pm.ID,
			MappingRuleID:      pm.MappingRuleID,
			SourcePropertyName: pm.SourcePropertyName,
			TargetPropertyName: pm.TargetPropertyName,
			Transformation:     pm.Transformation,
			CreatedOn:          pm.CreatedOn,
			ModifiedOn:         pm.ModifiedOn,
			CreatedBy:          pm.CreatedBy,
			ModifiedBy:         pm.ModifiedBy,
		})
	}

	return &dto.ResourceShapeExternalMappingRuleResponse{
		ID:               rule.ID,
		ResourceShapeID:  rule.ResourceShapeID,
		SystemID:         rule.SystemID,
		Priority:         rule.Priority,
		Pattern:          rule.Pattern,
		PropertyMappings: propertyMappings,
		CreatedOn:        rule.CreatedOn,
		CreatedBy:        rule.CreatedBy,
		ModifiedOn:       rule.ModifiedOn,
		ModifiedBy:       rule.ModifiedBy,
	}
}

func (s *ResourceShapeService) UpdateExternalMappingRule(ctx context.Context, mappingRuleID uuid.UUID, rule *dto.ResourceShapeExternalMappingRuleUpdateRequest) (*dto.ResourceShapeExternalMappingRuleResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	existingRule, err := s.repo.GetExternalMappingRule(ctx, mappingRuleID)
	if err != nil {
		if errors.Is(err, r.ErrNotExist) {
			return nil, dto.Error404NotFound("Entity not found")
		}
		logger.Error("failed to retrieve entity", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to retrieve entity", err)
	}

	// Make sure the user has the appropriate permissions
	if err := principal.AssertCanDoAction(authz.EntityUpdate, authz.Entity{
		Type:     authz.ResourceShapeExternalMapping,
		ID:       existingRule.ID.String(),
		TenantID: principal.TenantID,
	}, logger); err != nil {
		return nil, dto.Error404NotFound("resource shape external mapping not found")
	}

	if err := mergeutil.ApplyPatch(existingRule, rule); err != nil {
		logger.Error("failed to apply external mapping rule patch", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorParserType, "failed to update resource shape external mapping rule", err)
	}
	if rule.PropertyMappings != nil {
		// Validate that target property names exist in the resource shape
		if len(rule.PropertyMappings) > 0 {
			// Check for duplicate source property names
			seenSourceProperties := make(map[string]bool)
			for _, pm := range rule.PropertyMappings {
				if seenSourceProperties[pm.SourcePropertyName] {
					return nil, dto.Error400BadRequest(dto.ErrorValidationType,
						"duplicate source property name",
						errors.New("source_property_name '"+pm.SourcePropertyName+"' appears multiple times in the same rule"))
				}
				seenSourceProperties[pm.SourcePropertyName] = true
			}

			resourceShape, err := s.repo.GetResourceShape(ctx, existingRule.ResourceShapeID)
			if err != nil {
				logger.Error("error getting resource shape for validation", "error", err)
				return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "error getting resource shape for validation", err)
			}

			// Build a set of valid property names from the resource shape
			validPropertyNames := make(map[string]bool)
			for _, prop := range resourceShape.EffectiveShape.Properties {
				validPropertyNames[prop.Name] = true
			}

			// Validate each target property name
			for _, pm := range rule.PropertyMappings {
				if !validPropertyNames[pm.TargetPropertyName] {
					return nil, dto.Error400BadRequest(dto.ErrorValidationType,
						"invalid target property name",
						errors.New("target_property_name '"+pm.TargetPropertyName+"' does not exist in resource shape"))
				}
			}
		}

		userRef := model.UserReference{ID: principal.UserID}
		existingRule.PropertyMappings = convertPropertyMappingsToModel(rule.PropertyMappings, mappingRuleID, userRef)
	}
	existingRule.ModifiedBy = model.UserReference{ID: principal.UserID}
	existingRule.ModifiedOn = time.Now()

	// Repository handles property mappings automatically
	if err := s.repo.UpdateExternalMappingRule(ctx, existingRule); err != nil {
		logger.Error("error updating resource shape external mapping rule", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "error updating resource shape external mapping rule", err)
	}

	return s.GetExternalMappingRule(ctx, &mappingRuleID)
}

func (s *ResourceShapeService) DeleteExternalMappingRule(ctx context.Context, mappingRuleID uuid.UUID) dto.ProblemError {
	logger := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	mappingRule, err := s.repo.GetExternalMappingRule(ctx, mappingRuleID)
	if err != nil {
		if errors.Is(err, r.ErrNotExist) {
			return dto.Error404NotFound("Entity not found")
		}
		logger.Error("failed to retrieve entity", "error", err)
		return dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to retrieve entity", err)
	}

	// Make sure the user has the appropriate permissions
	if err := principal.AssertCanDoAction(authz.EntityDelete, authz.Entity{
		Type:     authz.ResourceShapeExternalMapping,
		ID:       mappingRule.ID.String(),
		TenantID: principal.TenantID,
	}, logger); err != nil {
		return dto.Error403Forbidden("Permission denied")
	}

	// delete the rule
	if err := s.repo.DeleteExternalMappingRule(ctx, mappingRuleID); err != nil {
		logger.Error("error deleting resource shape external mapping rule", "error", err)
		return dto.Error500InternalServerError(dto.ErrorDatabaseType, "error deleting resource shape external mapping rule", err)
	}

	return nil
}

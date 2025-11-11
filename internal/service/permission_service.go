package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"iqnect.ai/api/internal"
	"iqnect.ai/api/internal/authz"
	"iqnect.ai/api/internal/model"
	"iqnect.ai/api/internal/repository"
	"iqnect.ai/api/internal/service/dto"
)

type PermissionService struct {
	repo repository.EntitiesRepository
}

func NewPermissionService(
	repo repository.EntitiesRepository,
) *PermissionService {
	return &PermissionService{
		repo: repo,
	}
}

// ListPermissions retrieves all permissions for a given entity.
func (s *PermissionService) ListPermissions(ctx context.Context, entityType authz.EntityType, entityID string) ([]dto.EntityPermission, dto.ProblemError) {
	log := internal.GetLoggerFromContext(ctx, "function", "ListPermissions")

	// Validate entity existence and read capability
	if err := s.validateEntity(ctx, entityType, entityID, authz.EntityRead); err != nil {
		log.Warn("Entity validation failed", "entityType", entityType, "entityID", entityID, "error", err)
		return nil, dto.Error404NotFound("Entity not found or access denied")
	}

	// Fetch permissions
	tenantID := internal.GetPrincipalFromContext(ctx).TenantID
	actions, err := s.repo.GetActionsForEntity(ctx, tenantID, entityType.String(), entityID)
	if err != nil {
		log.Error("Failed to retrieve permissions", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to retrieve permissions", err)
	}
	// Map repository actions to service model
	permissions := make([]dto.EntityPermission, len(actions))

	for i, action := range actions {
		actionCopy := action
		permissions[i] = dto.FromAuthorizedActionDTO(&actionCopy, false)
	}

	if entityID != "*" {
		// Now retrieve the permissions for the entity that were inherited from the entity type
		entityTypeActions, err := s.repo.GetActionsForEntity(ctx, tenantID, entityType.String(), "*")
		if err != nil {
			log.Error("Failed to retrieve inherited permissions (wildcardEntity)", "error", err)
			return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to retrieve inherited permissions", err)
		}
		// append the inherited permissions to the permissions list
		for i := range entityTypeActions {
			permissions = append(permissions, dto.FromAuthorizedActionDTO(&entityTypeActions[i], true))
		}
	}

	if entityType != authz.AnyEntity {
		// Now retrieve the permissions for the entity that were inherited the wildcard entity type
		wildcardActions, err := s.repo.GetActionsForEntity(ctx, tenantID, "*", "*")
		if err != nil {
			log.Error("Failed to retrieve inherited permissions", "error", err)
			return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to retrieve inherited permissions", err)
		}
		// append the inherited permissions to the permissions list
		for i := range wildcardActions {
			permissions = append(permissions, dto.FromAuthorizedActionDTO(&wildcardActions[i], true))
		}
	}

	return permissions, nil
}

// GetPermission retrieves a specific permission by ID for an entity.
func (s *PermissionService) GetPermission(ctx context.Context, entityType authz.EntityType, entityID string, permissionID uuid.UUID) (*dto.EntityPermission, dto.ProblemError) {
	log := internal.GetLoggerFromContext(ctx, "function", "GetPermission")

	// Validate entity existence and read capability
	if err := s.validateEntity(ctx, entityType, entityID, authz.EntityRead); err != nil {
		log.Warn("Entity validation failed", "entityType", entityType, "entityID", entityID, "error", err)
		return nil, dto.Error404NotFound("Entity not found or access denied")
	}

	// Retrieve the permission
	actions, err := s.repo.GetActionsForEntity(ctx, internal.GetPrincipalFromContext(ctx).TenantID, entityType.String(), entityID)
	if err != nil {
		log.Error("Failed to retrieve permissions", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to retrieve permissions", err)
	}

	for _, action := range actions {
		if action.ID == permissionID {
			dto := dto.FromAuthorizedActionDTO(&action, false)
			return &dto, nil
		}
	}

	return nil, dto.Error404NotFound("Permission not found")
}

// GetValidActions retrieves valid actions for a specific entity type and ID.
func (s *PermissionService) GetValidActions(ctx context.Context, entityType authz.EntityType, entityID string) ([]dto.ActionTypeResponse, dto.ProblemError) {
	log := internal.GetLoggerFromContext(ctx, "function", "GetValidActions")

	// Validate entity existence and read capability
	if entityID != "*" {
		if err := s.validateEntity(ctx, entityType, entityID, authz.EntityRead); err != nil {
			log.Warn("Entity validation failed", "entityType", entityType, "entityID", entityID, "error", err)
			return nil, dto.Error404NotFound("Entity not found or access denied")
		}
	}

	// Retrieve valid actions for the entity type
	validActions := authz.GetValidActions(entityType, entityID)
	response := make([]dto.ActionTypeResponse, len(validActions))
	for i, action := range validActions {
		response[i] = dto.ActionTypeResponse{
			Name: action,
		}
	}
	return response, nil
}

// GetValidEntityTypes returns the entity types that support permissions.
func (s *PermissionService) GetValidEntityTypes(ctx context.Context) ([]dto.EntityTypeResponse, dto.ProblemError) {
	entityTypes := authz.GetValidEntityTypes()
	response := make([]dto.EntityTypeResponse, len(entityTypes))
	for i, entityType := range entityTypes {
		response[i] = dto.EntityTypeResponse{
			Name: entityType,
		}
	}
	return response, nil
}

// CreatePermission creates a new permission for a user or group.
func (s *PermissionService) CreatePermission(ctx context.Context, entityType authz.EntityType, entityID string, req *dto.CreateEntityPermissionRequest) (*dto.EntityPermission, dto.ProblemError) {
	log := internal.GetLoggerFromContext(ctx, "function", "CreatePermission")
	principal := internal.GetPrincipalFromContext(ctx)

	log.Info("Creating permission", "entityType", entityType, "entityID", entityID, "request", req)

	// Validate entity existence and user's access
	if err := s.validateEntity(ctx, entityType, entityID, authz.EntityRead); err != nil {
		log.Warn("Entity validation failed", "entityType", entityType, "entityID", entityID, "error", err)
		return nil, dto.Error404NotFound("Entity not found or access denied")
	}

	// Validate that the user can manage permissions on the entity
	if err := principal.AssertCanDoAction(authz.EntityManagePermissions, authz.Entity{
		ID:       entityID,
		Type:     entityType,
		TenantID: principal.TenantID,
	}, log); err != nil {
		log.Warn("Principal not authorized to manage permissions", "entityType", entityType, "entityID", entityID, "error", err)
		return nil, dto.Error403Forbidden("You are not authorized to manage permissions for this entity")
	}

	// Ensure the user has permission to grant this action.
	// This essentially means that a user with a permission can grant the same permission to another user.
	if err := principal.AssertCanDoAction(authz.ActionType(req.Action), authz.Entity{
		ID:       entityID,
		Type:     entityType,
		TenantID: principal.TenantID,
	}, log); err != nil {
		log.Warn("Principal not authorized to grant action", "action", req.Action, "entityType", entityType, "entityID", entityID, "error", err)
		return nil, dto.Error403Forbidden("You are not authorized to grant this permission")
	}

	// Create the permission
	permissionID := uuid.New()
	action := model.AuthorizedActionCreateDTO{
		ID:         permissionID,
		TenantID:   principal.TenantID.String(),
		UserID:     req.UserID,
		GroupID:    req.GroupID,
		Action:     req.Action,
		EntityType: entityType.String(),
		EntityID:   entityID,
		CreatedBy:  principal.UserID,
		ExpiresOn:  req.ExpiresOn,
	}

	if err := s.repo.CreateAuthorizedAction(ctx, &action); err != nil {
		log.Error("Failed to create permission", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to create permission", err)
	}

	// get the created permission
	return s.GetPermission(ctx, entityType, entityID, permissionID)
}

// UpdatePermission updates the expiration date of an existing permission.
func (s *PermissionService) UpdatePermission(ctx context.Context, entityType authz.EntityType, entityID string, permissionID uuid.UUID, req *dto.UpdateEntityPermissionRequest) (*dto.EntityPermission, dto.ProblemError) {
	log := internal.GetLoggerFromContext(ctx, "function", "UpdatePermission")
	principal := internal.GetPrincipalFromContext(ctx)

	log.Info("Updating permission", "entityType", entityType, "entityID", entityID, "permissionID", permissionID, "request", req)

	// Validate entity existence and user's access
	if err := s.validateEntity(ctx, entityType, entityID, authz.EntityRead); err != nil {
		log.Warn("Entity validation failed", "entityType", entityType, "entityID", entityID, "error", err)
		return nil, dto.Error404NotFound("Entity not found or access denied")
	}
	// Validate that the user can manage permissions on the entity
	if err := principal.AssertCanDoAction(authz.EntityManagePermissions, authz.Entity{
		ID:       entityID,
		Type:     entityType,
		TenantID: principal.TenantID,
	}, log); err != nil {
		log.Warn("Principal not authorized to manage permissions", "entityType", entityType, "entityID", entityID, "error", err)
		return nil, dto.Error403Forbidden("You are not authorized to manage permissions for this entity")
	}

	// Update the permission's expiration date
	updateDTO := model.AuthorizedActionUpdateDTO{
		ID:        permissionID,
		ExpiresOn: req.ExpiresOn,
	}
	if err := s.repo.UpdateAuthorizedAction(ctx, &updateDTO); err != nil {
		log.Error("Failed to update permission", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to update permission", err)
	}

	// get the updated permission
	return s.GetPermission(ctx, entityType, entityID, permissionID)
}

// DeletePermission removes an existing permission.
func (s *PermissionService) DeletePermission(ctx context.Context, entityType authz.EntityType, entityID string, permissionID uuid.UUID) dto.ProblemError {
	log := internal.GetLoggerFromContext(ctx, "function", "DeletePermission")
	principal := internal.GetPrincipalFromContext(ctx)

	log.Info("Deleting permission", "entityType", entityType, "entityID", entityID, "permissionID", permissionID)

	// Validate entity existence and user's access
	if err := s.validateEntity(ctx, entityType, entityID, authz.EntityRead); err != nil {
		log.Warn("Entity validation failed", "entityType", entityType, "entityID", entityID, "error", err)
		return dto.Error404NotFound("Entity not found or access denied")
	}

	// Validate that the user can manage permissions on the entity
	if err := principal.AssertCanDoAction(authz.EntityManagePermissions, authz.Entity{
		ID:       entityID,
		Type:     entityType,
		TenantID: principal.TenantID,
	}, log); err != nil {
		log.Warn("Principal not authorized to manage permissions", "entityType", entityType, "entityID", entityID, "error", err)
		return dto.Error403Forbidden("You are not authorized to manage permissions for this entity")
	}

	// Delete the permission
	if err := s.repo.DeleteAuthorizedAction(ctx, permissionID); err != nil {
		log.Error("Failed to delete permission", "error", err)
		return dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to delete permission", err)
	}

	return nil
}

func (s *PermissionService) GetPermissionsForUser(ctx context.Context, userID uuid.UUID) (*dto.UserGroupAccessList, dto.ProblemError) {
	log := internal.GetLoggerFromContext(ctx, "function", "GetPermissionsForUser")

	// Validate user existence
	if _, err := s.repo.GetUser(ctx, userID); err != nil {
		if errors.Is(err, repository.ErrNotExist) {
			log.Warn("User not found", "userID", userID, "error", err)
			return nil, dto.Error404NotFound("User not found")
		} else {
			log.Error("Failed to retrieve user", "userID", userID, "error", err)
			return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to retrieve user", err)
		}
	}
	// Check that the current principal has permission to view the user's permissions
	principal := internal.GetPrincipalFromContext(ctx)
	if err := principal.AssertCanDoAction(authz.EntityRead, authz.Entity{
		ID:       userID.String(),
		Type:     authz.UserEntity,
		TenantID: principal.TenantID,
	}, log); err != nil {
		log.Warn("Principal not authorized to view user permissions", "userID", userID, "error", err)
		return nil, dto.Error403Forbidden("You are not authorized to view this user's permissions")
	}

	selfActions, err := s.repo.GetActionsForUser(ctx, userID)
	if err != nil {
		log.Error("Failed to retrieve permissions", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to retrieve permissions", err)
	}

	// Map repository actions to service model
	permissions := make([]dto.EntityPermission, len(selfActions))
	for i, action := range selfActions {
		actionCopy := action
		permissions[i] = dto.FromAuthorizedActionDTO(&actionCopy, false)
	}
	// Now for each group, get the actions
	groups, err := s.repo.GetGroupsForUser(ctx, userID)
	if err != nil {
		log.Error("Failed to retrieve groups for user", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to retrieve groups for user", err)
	}
	groupPermissions := make([]dto.GroupPermissions, len(groups))
	// For each group, get the actions, and add them to the list
	for i, group := range groups {
		groupActions, err := s.repo.GetActionsForGroup(ctx, group.ID)
		if err != nil {
			log.Error("Failed to retrieve permissions for group", "groupID", group.ID, "error", err)
			return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to retrieve permissions for group", err)
		}
		actions := make([]dto.EntityPermission, len(groupActions))
		for j, action := range groupActions {
			actionCopy := action // Create a copy of the iteration variable
			actions[j] = dto.FromAuthorizedActionDTO(&actionCopy, false)
		}
		groupPermissions[i] = dto.GroupPermissions{Permissions: actions, Group: group}
	}

	return &dto.UserGroupAccessList{
		Self:      permissions,
		Inherited: groupPermissions,
	}, nil
}

func (s *PermissionService) GetPermissionsForGroup(ctx context.Context, groupID uuid.UUID) (*dto.UserGroupAccessList, dto.ProblemError) {
	log := internal.GetLoggerFromContext(ctx, "function", "GetPermissionsForGroup")

	// Validate group existence
	if _, err := s.repo.GetGroup(ctx, groupID); err != nil {
		log.Warn("group not found", "groupID", groupID, "error", err)
		return nil, dto.Error404NotFound("User not found")
	}

	selfActions, err := s.repo.GetActionsForGroup(ctx, groupID)
	if err != nil {
		log.Error("Failed to retrieve permissions", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to retrieve permissions", err)
	}

	// Map repository actions to service model
	permissions := make([]dto.EntityPermission, len(selfActions))
	for i, action := range selfActions {
		actionCopy := action
		permissions[i] = dto.FromAuthorizedActionDTO(&actionCopy, false)
	}

	return &dto.UserGroupAccessList{
		Self:      permissions,
		Inherited: make([]dto.GroupPermissions, 0),
	}, nil
}

func (s *PermissionService) CanPerformAction(ctx context.Context, userID uuid.UUID, req dto.CanPerformActionRequest) (*dto.CanPerformActionResponse, dto.ProblemError) {
	log := internal.GetLoggerFromContext(ctx, "function", "CanPerformAction")

	user, perr := s.repo.GetUser(ctx, userID)
	// Validate user existence
	if perr != nil {
		if errors.Is(perr, repository.ErrNotExist) {
			log.Warn("User not found", "userID", userID, "error", perr)
			return nil, dto.Error404NotFound("User not found")
		} else {
			log.Error("Failed to retrieve user", "userID", userID, "error", perr)
			return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to retrieve user", perr)
		}
	}
	// Check that the current principal has permission to view the user's permissions
	principal := internal.GetPrincipalFromContext(ctx)
	if err := principal.AssertCanDoAction(authz.EntityRead, authz.Entity{
		ID:       userID.String(),
		Type:     authz.UserEntity,
		TenantID: principal.TenantID,
	}, log); err != nil {
		log.Warn("Principal not authorized to view user permissions", "userID", userID, "error", err)
		return nil, dto.Error403Forbidden("You are not authorized to view this user's permissions")
	}

	actions, err := s.repo.GetAllActionsForUser(ctx, userID)
	if err != nil {
		log.Error("failed to get user actions", "error", err.Error())
		return nil, dto.Error500AuthInternalServerError()
	}
	principalToTest := dto.NewPrincipal(user.ID, user.TenantID, principal.SystemID, actions)

	res := authz.EvaluatePolicy(authz.Input{
		User: authz.User{
			UserID:            principalToTest.UserID,
			TenantID:          principalToTest.TenantID,
			AuthorizedActions: principalToTest.AuthorizedActions,
			Groups:            principalToTest.Groups,
		},
		Action: req.Action,
		Entity: req.Entity,
	}, log)

	currentUserPermissions, err := s.GetPermissionsForUser(ctx, principal.UserID)
	if err != nil {
		log.Error("Failed to retrieve current user permissions", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to retrieve current user permissions", err)
	}

	return &dto.CanPerformActionResponse{
		Allow:       res.Allow,
		Reason:      res.Reason,
		Permissions: *currentUserPermissions,
	}, nil
}

// validateEntity validates the existence and access permissions of an entity.
func (s *PermissionService) validateEntity(ctx context.Context, entityType authz.EntityType, entityID string, requiredAction authz.ActionType) error {
	principal := internal.GetPrincipalFromContext(ctx)

	// Validate entity existence
	if entityID != "*" {
		var err error
		switch entityType {
		case authz.SystemEntity:
			_, err = s.repo.GetSystem(ctx, uuid.MustParse(entityID))
		case authz.TenantEntity:
			_, err = s.repo.GetTenant(ctx, uuid.MustParse(entityID))
		case authz.ProjectEntity:
			_, err = s.repo.GetProject(ctx, uuid.MustParse(entityID))
		case authz.UserEntity:
			_, err = s.repo.GetUser(ctx, uuid.MustParse(entityID))
		case authz.GroupEntity:
			_, err = s.repo.GetGroup(ctx, uuid.MustParse(entityID))
		case authz.ResourceShapeEntity:
			_, err = s.repo.GetResourceShape(ctx, uuid.MustParse(entityID))
		case authz.AISnippetEntity:
			_, err = s.repo.GetSnippet(ctx, uuid.MustParse(entityID))
		case authz.AIPromptTemplateEntity:
			_, err = s.repo.GetPromptTemplate(ctx, uuid.MustParse(entityID))
		case authz.AIProviderEntity:
			_, err = s.repo.GetAIProvider(ctx, principal.TenantID, uuid.MustParse(entityID))
		case authz.ResourceShapeExternalMapping:
			_, err = s.repo.GetExternalMappingRule(ctx, uuid.MustParse(entityID))
		default:
			return fmt.Errorf("invalid entity type: %s", entityType)
		}
		if err != nil {
			return err
		}
	}

	// Validate access permissions
	return principal.AssertCanDoAction(requiredAction, authz.Entity{
		ID:       entityID,
		Type:     entityType,
		TenantID: principal.TenantID,
	}, internal.GetLoggerFromContext(ctx))
}

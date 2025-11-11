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

type GroupService struct {
	repo repository.EntitiesRepository
}

func NewGroupService(repo repository.EntitiesRepository) *GroupService {
	return &GroupService{
		repo: repo,
	}
}

// ListGroups retrieves all groups for the tenant of the current user.
func (s *GroupService) ListGroups(ctx context.Context) ([]*dto.GroupResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	groups, err := s.repo.GetAllGroupsForTenant(ctx, principal.TenantID)
	if err != nil {
		logger.Error("failed to retrieve groups", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to retrieve groups", err)
	}

	result := make([]*dto.GroupResponse, 0, len(groups))
	for i, group := range groups {
		if err := principal.AssertCanDoAction(authz.EntityRead, authz.Entity{
			ID:       group.ID.String(),
			Type:     authz.GroupEntity,
			TenantID: group.TenantID,
		}, logger); err != nil {
			continue
		}

		result = append(result, dto.FromRepositoryModel(&groups[i]))
	}
	return result, nil
}

// GetGroup retrieves a group by its ID.
func (s *GroupService) GetGroup(ctx context.Context, groupID uuid.UUID) (*dto.GroupResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	group, err := s.repo.GetGroup(ctx, groupID)
	if err != nil {
		if errors.Is(err, repository.ErrNotExist) {
			return nil, dto.Error404NotFound("Group not found")
		}
		logger.Error("failed to retrieve group", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to retrieve group", err)
	}

	// Validate that the user has permissions to read the group.
	if err := principal.AssertCanDoAction(authz.EntityRead, authz.Entity{
		ID:       group.ID.String(),
		Type:     authz.GroupEntity,
		TenantID: group.TenantID,
	}, logger); err != nil {
		return nil, dto.Error403Forbidden("Permission denied")
	}

	return dto.FromRepositoryModel(group), nil
}

// CreateGroup creates a new group.
func (s *GroupService) CreateGroup(ctx context.Context, req *dto.GroupCreateRequest) (*dto.GroupResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	// Validate that the user has permissions to create groups.
	if err := principal.AssertCanDoAction(authz.EntityCreate, authz.Entity{
		Type:     authz.GroupEntity,
		TenantID: principal.TenantID,
	}, logger); err != nil {
		return nil, dto.Error403Forbidden("Permission denied")
	}

	group := &model.GroupCreateDTO{
		ID:        uuid.New(),
		TenantID:  principal.TenantID,
		Name:      req.Name,
		CreatedBy: principal.UserID,
	}

	err := s.repo.WithinTransaction(ctx, func(tranTx context.Context) error {
		// Create the group.
		if err := s.repo.CreateGroup(tranTx, group); err != nil {
			logger.Error("failed to create group", "error", err)
			return fmt.Errorf("failed to create group: %w", err)
		}

		// Set members if provided.
		if len(req.Members) > 0 {
			if err := s.repo.SetGroupMembers(tranTx, group.ID, req.Members); err != nil {
				logger.Error("failed to set group members", "error", err)
				return fmt.Errorf("failed to set group members: %w", err)
			}
		}

		// Make sure the user creating the group has all the permissions within the group.
		authActions, err := s.repo.CreateAndGetAuthorizedActions(tranTx, model.NewManageAuthorizedActionCreateDTO(
			group.TenantID.String(), principal.UserID, authz.GroupEntity, group.ID.String()))
		if err != nil {
			logger.Error("Failed to create group authorized action", "error", err)
			return dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to create group authorized action", err)
		}
		// Refresh the principal authorized actions, as the user now has the required permissions to manage the group.
		principal.UpdateAuthorizedActions(authActions)
		return nil
	})
	if err != nil {
		logger.Error("transaction failed", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to create group", err)
	}

	return s.GetGroup(ctx, group.ID)
}

// UpdateGroup updates an existing group's details.
func (s *GroupService) UpdateGroup(ctx context.Context, groupID uuid.UUID, req *dto.GroupUpdateRequest) (*dto.GroupResponse, dto.ProblemError) {
	logger := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	group, err := s.repo.GetGroup(ctx, groupID)
	if err != nil {
		if errors.Is(err, repository.ErrNotExist) {
			return nil, dto.Error404NotFound("Group not found")
		}
		logger.Error("failed to retrieve group", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to retrieve group", err)
	}

	// Validate that the user has permissions to update the group.
	if err := principal.AssertCanDoAction(authz.EntityUpdate, authz.Entity{
		ID:       group.ID.String(),
		Type:     authz.GroupEntity,
		TenantID: group.TenantID,
	}, logger); err != nil {
		return nil, dto.Error403Forbidden("Permission denied")
	}

	update := &model.GroupUpdateDTO{
		ID:         groupID,
		Name:       req.Name,
		ModifiedBy: principal.UserID,
	}

	err = s.repo.WithinTransaction(ctx, func(tranTx context.Context) error {
		// Update group details.
		if req.Name != "" {
			if err := s.repo.UpdateGroup(tranTx, update); err != nil {
				logger.Error("failed to update group", "error", err)
				return fmt.Errorf("failed to update group: %w", err)
			}
		}

		// Update members if provided.
		if req.Members != nil {
			if err := s.repo.SetGroupMembers(tranTx, groupID, req.Members); err != nil {
				logger.Error("failed to update group members", "error", err)
				return fmt.Errorf("failed to update group members: %w", err)
			}
		}
		return nil
	})
	if err != nil {
		logger.Error("transaction failed", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to update group", err)
	}

	return s.GetGroup(ctx, groupID)
}

// DeleteGroup deletes a group by its ID.
func (s *GroupService) DeleteGroup(ctx context.Context, groupID uuid.UUID) dto.ProblemError {
	logger := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	group, err := s.repo.GetGroup(ctx, groupID)
	if err != nil {
		if errors.Is(err, repository.ErrNotExist) {
			return dto.Error404NotFound("Group not found")
		}
		logger.Error("failed to retrieve group", "error", err)
		return dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to retrieve group", err)
	}

	// Validate that the user has permissions to delete the group.
	if err := principal.AssertCanDoAction(authz.EntityDelete, authz.Entity{
		ID:       group.ID.String(),
		Type:     authz.GroupEntity,
		TenantID: group.TenantID,
	}, logger); err != nil {
		return dto.Error403Forbidden("Permission denied")
	}

	err = s.repo.DeleteGroup(ctx, groupID)

	if err != nil {
		logger.Error("failed to delete group", "error", err)
		return dto.Error500InternalServerError(dto.ErrorDatabaseType, "failed to delete group", err)
	}

	return nil
}

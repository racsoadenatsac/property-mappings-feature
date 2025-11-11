package dto

import (
	"github.com/google/uuid"
	"iqnect.ai/api/internal/authz"
	"iqnect.ai/api/internal/model"
	"time"
)

// EntityPermission represents a permission for a user or group to perform an action on an entity.
type EntityPermission struct {
	ID         uuid.UUID                `json:"id"`
	User       *model.UserReference     `json:"user,omitempty"`
	Group      *model.GroupReferenceDTO `json:"group,omitempty"`
	Action     string                   `json:"action"`
	CreatedOn  time.Time                `json:"created_on"`
	CreatedBy  model.UserReference      `json:"created_by"`
	ExpiresOn  *time.Time               `json:"expires_on"`
	EntityType string                   `json:"entity_type"`
	EntityID   string                   `json:"entity_id"`
	TenantID   string                   `json:"tenant_id"`
	Inherited  bool                     `json:"inherited"`
}

type GroupPermissions struct {
	Group       model.GroupReferenceDTO `json:"group"`
	Permissions []EntityPermission      `json:"permissions"`
}

type UserGroupAccessList struct {
	Self      []EntityPermission `json:"self"`
	Inherited []GroupPermissions `json:"inherited"`
}

func FromAuthorizedActionDTO(dto *model.AuthorizedActionDTO, inherited bool) EntityPermission {
	return EntityPermission{
		ID:         dto.ID,
		User:       dto.User,
		Group:      dto.Group,
		Action:     dto.Action,
		CreatedOn:  dto.CreatedOn,
		CreatedBy:  dto.CreatedBy,
		ExpiresOn:  dto.ExpiresOn,
		EntityType: dto.EntityType,
		EntityID:   dto.EntityID,
		TenantID:   dto.TenantID,
		Inherited:  inherited,
	}
}

// CreateEntityPermissionRequest represents the input to create a permission.
type CreateEntityPermissionRequest struct {
	UserID    *uuid.UUID `json:"user_id,omitempty" validate:"required_without=GroupID"`
	GroupID   *uuid.UUID `json:"group_id,omitempty" validate:"required_without=UserID"`
	Action    string     `json:"action" validate:"required"`
	ExpiresOn *time.Time `json:"expires_on,omitempty" validate:"omitempty"`
}

// UpdateEntityPermissionRequest represents the input to update a permission.
type UpdateEntityPermissionRequest struct {
	ExpiresOn *time.Time `json:"expires_on,omitempty" validate:"required"`
}

type CanPerformActionRequest struct {
	Entity authz.Entity     `json:"entity" validate:"required"`
	Action authz.ActionType `json:"action" validate:"required"`
}

type CanPerformActionResponse struct {
	Allow       bool                `json:"allow"`
	Reason      string              `json:"reason,omitempty"`
	Permissions UserGroupAccessList `json:"permissions,omitempty"`
}

type ActionTypeResponse struct {
	Name authz.ActionType `json:"name"`
}

type EntityTypeResponse struct {
	Name authz.EntityType `json:"name"`
}

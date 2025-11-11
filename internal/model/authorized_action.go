package model

import (
	"time"

	"github.com/google/uuid"
	"iqnect.ai/api/internal/authz"
)

// AuthorizedActionDTO represents a permission for a user or group to perform an action on a resource.
type AuthorizedActionDTO struct {
	ID uuid.UUID `json:"id" db:"id"`
	// Identifier for which tenant this action belongs to.
	// A wildcard (*) can be used to mark it as applying for all tenants
	TenantID   string             `json:"tenant_id" db:"tenant_id"`
	User       *UserReference     `json:"user,omitempty" db:"user"`
	Group      *GroupReferenceDTO `json:"group,omitempty" db:"group"`
	Action     string             `json:"action" db:"action"`
	EntityType string             `json:"entity_type" db:"entity_type"`
	EntityID   string             `json:"entity_id" db:"entity_id"`
	CreatedOn  time.Time          `json:"created_on" db:"created_on"`
	CreatedBy  UserReference      `json:"created_by" db:"created_by"`
	ExpiresOn  *time.Time         `json:"expires_on" db:"expires_on"`
}

// AuthorizedActionCreateDTO defines the input fields required to create an authorized action.
type AuthorizedActionCreateDTO struct {
	ID         uuid.UUID  `json:"id"`
	TenantID   string     `json:"tenant_id" validate:"required"`
	UserID     *uuid.UUID `json:"user_id,omitempty"`
	GroupID    *uuid.UUID `json:"group_id,omitempty"`
	Action     string     `json:"action" validate:"required"`
	EntityType string     `json:"entity_type" validate:"required"`
	EntityID   string     `json:"entity_id" validate:"required"`
	CreatedBy  uuid.UUID  `json:"created_by" validate:"required"`
	ExpiresOn  *time.Time `json:"expires_on" validate:"required"`
}

// NewManageAuthorizedActionCreateDTO creates a new AuthorizedActionCreateDTO for managing all actions for an entity by a specific user.
func NewManageAuthorizedActionCreateDTO(tenantID string, userID uuid.UUID, entityType authz.EntityType, entityID string) *AuthorizedActionCreateDTO {
	return &AuthorizedActionCreateDTO{
		ID:         uuid.New(),
		TenantID:   tenantID,
		UserID:     &userID,
		GroupID:    nil,
		Action:     "*",
		EntityType: entityType.String(),
		EntityID:   entityID,
		CreatedBy:  userID,
		ExpiresOn:  nil,
	}
}

// AuthorizedActionUpdateDTO defines the fields required to update an authorized action.
type AuthorizedActionUpdateDTO struct {
	ID        uuid.UUID  `json:"id" validate:"required"`
	ExpiresOn *time.Time `json:"expires_on" validate:"required"`
}

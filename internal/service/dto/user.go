package dto

import (
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"iqnect.ai/api/internal/authz"
	"iqnect.ai/api/internal/constants"
	"iqnect.ai/api/internal/model"
)

// NewUserRequest is the request object for creating a new user.
type NewUserRequest struct {
	SSOID       string          `json:"sso_id" validate:"omitempty"`
	DisplayName string          `json:"display_name" validate:"not_blank"`
	Email       string          `json:"email" validate:"not_blank,email"`
	State       model.UserState `json:"state" validate:"required,oneof=ENABLED DISABLED"`
}

// UserResponse represents an existing user in the system.
type UserResponse struct {
	ID          uuid.UUID           `json:"id"`
	TenantID    uuid.UUID           `json:"tenant_id"`
	SSOID       string              `json:"sso_id"`
	DisplayName string              `json:"display_name"`
	Email       string              `json:"email"`
	State       model.UserState     `json:"state"`
	CreatedOn   time.Time           `json:"created_on"`
	ModifiedOn  time.Time           `json:"modified_on"`
	CreatedBy   model.UserReference `json:"created_by"`
	ModifiedBy  model.UserReference `json:"modified_by"`
	LastLoginOn time.Time           `json:"last_login_on"`
}

// UserBulkRequestCreationDTO represents the request to create multiple users.
type UserBulkRequestCreationDTO struct {
	Users []NewUserRequest `json:"users" validate:"required,dive"`
}

// UserBulkResultUploadDTO represents the result of each user creation attempt.
type UserBulkResultUploadDTO struct {
	Success []UserResponse                 `json:"success"`
	Failed  []UserBulkResultErrorUploadDTO `json:"failed"`
}

// UserBulkResultErrorUploadDTO contains details about failed user creation attempts.
type UserBulkResultErrorUploadDTO struct {
	Request NewUserRequest `json:"request"`
	Error   string         `json:"error"`
}

// UpdateUserRequest is the request object for updating a user that already exists in the system.
type UpdateUserRequest struct {
	SSOID       *string          `json:"sso_id,omitempty" validate:"omitempty"`
	DisplayName *string          `json:"display_name,omitempty" validate:"omitempty"`
	Email       *string          `json:"email,omitempty" validate:"omitempty,email"`
	State       *model.UserState `json:"state,omitempty" validate:"omitempty,oneof=ENABLED DISABLED"`
}

var (
	anonUUID      = uuid.MustParse("99999999-0000-4000-8000-000000000000")
	AnonymousUser = &Principal{
		UserID:   anonUUID,
		SystemID: anonUUID,
		TenantID: anonUUID,
	}
	IQNECTSystemUser = &Principal{
		UserID:   constants.SystemUserID,
		TenantID: constants.SystemTenantID,
		SystemID: constants.UnknownSystemID,
	}
)

// AuditUser is used for auditing, and while it
// may be the same as Principal, for now, their paths may diverge in the future
type AuditUser struct {
	UserID   uuid.UUID `json:"user_id"`
	TenantID uuid.UUID `json:"tenant_id"`
	SystemID uuid.UUID `json:"system_id"`
}

// Principal represents an active user in the system.
type Principal struct {
	UserID   uuid.UUID `json:"user_id" validate:"required,uuid"`
	TenantID uuid.UUID `json:"tenant_id" validate:"required,uuid"`
	SystemID uuid.UUID `json:"system_id" validate:"required,uuid"`
	// AuthorizedActions is a list of actions that the user is authorized to perform.
	AuthorizedActions []authz.Action `json:"authorized_actions" validate:"required,dive"`
	// Groups is a list of groups that the user is a member of, with their own authorized actions.
	Groups []authz.Group `json:"groups" validate:"required,dive"`
}

// NewPrincipal creates a new Principal object.
func NewPrincipal(userID, tenantID, systemID uuid.UUID, authActions []model.AuthorizedActionDTO) *Principal {
	user := &Principal{
		UserID:   userID,
		TenantID: tenantID,
		SystemID: systemID,
	}
	user.UpdateAuthorizedActions(authActions)
	return user
}

func makeAuthzAction(action model.AuthorizedActionDTO) authz.Action {
	return authz.Action{
		ID:         action.ID,
		Action:     authz.ActionType(action.Action),
		EntityType: authz.EntityType(action.EntityType),
		EntityID:   action.EntityID,
		TenantID:   action.TenantID,
		ExpiresOn:  action.ExpiresOn,
	}
}

// IsAnonymous checks if the user is an anonymous user, meaning they are not authenticated.
func (au *Principal) IsAnonymous() bool {
	return au == AnonymousUser
}

// AssertCanDoAction checks if the user is authorized to perform the given action on the resource.
func (au *Principal) AssertCanDoAction(action authz.ActionType, entity authz.Entity, logger *slog.Logger) ProblemError {
	res := authz.EvaluatePolicy(authz.Input{
		User: authz.User{
			UserID:            au.UserID,
			TenantID:          au.TenantID,
			AuthorizedActions: au.AuthorizedActions,
			Groups:            au.Groups,
		},
		Action: action,
		Entity: entity,
	}, logger)
	if !res.Allow {
		entityID := entity.ID
		if entityID == "" {
			entityID = "N/A"
		}
		return Error403Forbidden(fmt.Sprintf("User lacks authorized action '%s' for entity: '%s'(%s)", action, entity.Type, entityID))
	} else {
		return nil
	}
}

// AssertCanDoAnyAction checks if the user is authorized to perform any of the given actions on the resource.
func (au *Principal) AssertCanDoAnyAction(actions []authz.ActionType, entity authz.Entity, logger *slog.Logger) ProblemError {
	for _, action := range actions {
		res := authz.EvaluatePolicy(authz.Input{
			User: authz.User{
				UserID:            au.UserID,
				TenantID:          au.TenantID,
				AuthorizedActions: au.AuthorizedActions,
				Groups:            au.Groups,
			},
			Action: action,
			Entity: entity,
		}, logger)
		if res.Allow {
			return nil
		}
	}

	// If none of the actions are allowed, return a 403 Forbidden error
	entityID := entity.ID
	if entityID == "" {
		entityID = "N/A"
	}
	return Error403Forbidden(fmt.Sprintf("User lacks authorized actions '%v' for entity: %s(%s)", actions, entity.Type, entityID))
}

// UpdateAuthorizedActions updates the authorized actions of the principal based on the provided list.
func (au *Principal) UpdateAuthorizedActions(authActions []model.AuthorizedActionDTO) {
	// Group the actions if they were applied on the user or are inherited from a group.
	groupsMap := make(map[uuid.UUID][]authz.Action)
	selfActions := make([]authz.Action, 0, len(authActions))
	for _, action := range authActions {
		if action.Group != nil && action.Group.ID != uuid.Nil {
			groupID := action.Group.ID
			groupsMap[groupID] = append(groupsMap[groupID], makeAuthzAction(action))
		} else if (action.Group == nil || action.Group.ID == uuid.Nil) && (action.User != nil && action.User.ID == au.UserID) {
			selfActions = append(selfActions, makeAuthzAction(action))
		}
	}
	groups := make([]authz.Group, 0, len(groupsMap))
	// Now we have all groups, transform them into an array
	for groupID, actions := range groupsMap {
		groups = append(groups, authz.Group{
			GroupID:           groupID,
			AuthorizedActions: actions,
		})
	}
	au.AuthorizedActions = selfActions
	au.Groups = groups
}

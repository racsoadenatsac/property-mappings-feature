package authz

import (
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
)

// EvaluatePolicy evaluates whether a user is authorized to perform a specified action on a given entity.
// It considers both direct permissions assigned to the user and permissions inherited from their groups.
// The function returns a Result indicating whether the action is allowed and any reasons for the decision.
func EvaluatePolicy(input Input, logger *slog.Logger) Result {
	logger.Debug("Evaluating policy with input",
		"user_id", input.User.UserID,
		"tenant_id", input.User.TenantID,
		"action", input.Action,
		"entity", input.Entity,
	)
	err := validate.Struct(input)
	if err != nil {
		logger.Error("Validation failed", "error", err, "action", input.Action, "entity", input.Entity, "user", input.User)
		return Result{Allow: false, Reason: "input failed validation, at " + err.Error()}
	}

	// User authentication check
	isAuthenticatedUser := input.User.UserID != uuid.Nil

	// A user must always be able to read and write its own user entity
	if input.Entity.Type == UserEntity && input.Entity.ID == input.User.UserID.String() {
		if input.Action == EntityRead || input.Action == EntityUpdate {
			return Result{
				Allow:  true,
				Reason: "User is performing action on their own user entity",
			}
		}
	}

	// Evaluate direct user's authorized action
	hasAuthorizedAction, authActionID := checkAuthorizedAction(input.User.AuthorizedActions, input.Action, input.Entity)

	// Evaluate group's authorized action
	hasGroupAuthorizedAction, groupReason, groupActionID := checkGroupAuthorizedAction(input.User.Groups, input.Action, input.Entity)

	// Determine the "allow" and "deny" reasons
	var result Result
	if !isAuthenticatedUser {
		result = Result{
			Allow:  false,
			Reason: "User is not authenticated",
		}
	} else if hasAuthorizedAction {
		result = Result{
			Allow:  true,
			Reason: fmt.Sprintf("Access allowed due to user's authorized action (action_id: %s).", authActionID),
		}
	} else if hasGroupAuthorizedAction {
		result = Result{
			Allow:  true,
			Reason: fmt.Sprintf("%s (action_id: %s).", groupReason, groupActionID),
		}
	} else {
		result = Result{
			Allow:  false,
			Reason: "User lacks authorized action for entity",
		}
	}

	logger.Debug("Policy evaluation result", "allow", result.Allow, "reason", result.Reason)

	return result
}

// checkAuthorizedAction evaluates if the user's direct actions contain the required permission for a entity.
func checkAuthorizedAction(authorizedActions []Action, action ActionType, entity Entity) (bool, uuid.UUID) {
	for _, authAction := range authorizedActions {
		if !isActionExpired(authAction) &&
			tenantMatch(authAction.TenantID, entity.TenantID.String()) &&
			actionMatch(authAction.Action, action) &&
			entityTypeMatch(authAction.EntityType, entity.Type) &&
			entityMatch(authAction, entity) {
			return true, authAction.ID
		}
	}
	return false, uuid.Nil
}

// checkGroupAuthorizedAction evaluates if any of the user's group actions contain the required permission for a entity.
func checkGroupAuthorizedAction(groups []Group, action ActionType, entity Entity) (bool, string, uuid.UUID) {
	for _, group := range groups {
		for _, authAction := range group.AuthorizedActions {
			if !isActionExpired(authAction) &&
				tenantMatch(authAction.TenantID, entity.TenantID.String()) &&
				actionMatch(authAction.Action, action) &&
				entityTypeMatch(authAction.EntityType, entity.Type) &&
				entityMatch(authAction, entity) {
				reason := fmt.Sprintf("Access allowed due to group's authorized action (group_id: %s)", group.GroupID)
				return true, reason, authAction.ID
			}
		}
	}
	return false, "", uuid.Nil
}

// isActionExpired checks if an action is expired based on the current time.
func isActionExpired(action Action) bool {
	return action.ExpiresOn != nil && action.ExpiresOn.Before(time.Now())
}

// tenantMatch checks if the action's tenant matches the entity's tenant, or if it's a wildcard.
func tenantMatch(actionTenantID, entityTenantID string) bool {
	return actionTenantID == "*" || actionTenantID == entityTenantID
}

// Match action, including wildcards
func actionMatch(authAction, inputAction ActionType) bool {
	return authAction == "*" || authAction == inputAction
}

// Match entity type, including wildcards
func entityTypeMatch(authEntityType, inputEntityType EntityType) bool {
	return authEntityType == "*" || authEntityType == inputEntityType
}

// Match entity ID, including wildcards
func entityMatch(action Action, entity Entity) bool {
	// If ID is not specified or is "*", the action applies to all entities of that type
	if action.EntityID == "" || action.EntityID == "*" {
		return true
	}

	// Match the entity ID exactly
	return action.EntityID == entity.ID
}

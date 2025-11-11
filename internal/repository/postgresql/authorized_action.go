package postgresql

import (
	"context"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"iqnect.ai/api/internal"
	"iqnect.ai/api/internal/model"
)

func (r *postgresRepository) CreateAuthorizedAction(ctx context.Context, action *model.AuthorizedActionCreateDTO) error {
	return execute(ctx, r.conn(ctx), createAuthorizedActionSQL, pgx.NamedArgs{
		"id":          action.ID,
		"tenant_id":   action.TenantID,
		"user_id":     action.UserID,
		"group_id":    action.GroupID,
		"action":      action.Action,
		"entity_type": action.EntityType,
		"entity_id":   action.EntityID,
		"created_by":  action.CreatedBy,
		"expires_on":  action.ExpiresOn,
	})
}

func (r *postgresRepository) CreateAndGetAuthorizedActions(ctx context.Context, action *model.AuthorizedActionCreateDTO) ([]model.AuthorizedActionDTO, error) {
	principal := internal.GetPrincipalFromContext(ctx)

	err := r.CreateAuthorizedAction(ctx, action)
	if err != nil {
		return nil, err
	}

	authActions, err := r.GetActionsForUser(ctx, principal.UserID)
	if err != nil {
		return nil, err
	}

	return authActions, nil
}

func (r *postgresRepository) DeleteAuthorizedAction(ctx context.Context, actionID uuid.UUID) error {
	return execute(ctx, r.conn(ctx), deleteAuthorizedActionSQL, pgx.NamedArgs{"id": actionID})
}

func (r *postgresRepository) UpdateAuthorizedAction(ctx context.Context, action *model.AuthorizedActionUpdateDTO) error {
	return execute(ctx, r.conn(ctx), updateAuthorizedActionSQL, pgx.NamedArgs{
		"id":         action.ID,
		"expires_on": action.ExpiresOn,
	})
}

func (r *postgresRepository) GetActionsForEntity(ctx context.Context, tenantID uuid.UUID, entityType, entity string) ([]model.AuthorizedActionDTO, error) {
	return getMany[model.AuthorizedActionDTO](ctx, r.conn(ctx), getAuthorizedActionsForEntitySQL, pgx.NamedArgs{
		"tenant_id":   tenantID,
		"entity_type": entityType,
		"entity_id":   entity,
	})
}

func (r *postgresRepository) GetActionsForUser(ctx context.Context, userID uuid.UUID) ([]model.AuthorizedActionDTO, error) {
	return getMany[model.AuthorizedActionDTO](ctx, r.conn(ctx), getAuthorizedActionsForUserSQL, pgx.NamedArgs{
		"user_id": userID,
	})
}

func (r *postgresRepository) GetActionsForGroup(ctx context.Context, groupID uuid.UUID) ([]model.AuthorizedActionDTO, error) {
	return getMany[model.AuthorizedActionDTO](ctx, r.conn(ctx), getAuthorizedActionsForGroupSQL, pgx.NamedArgs{
		"group_id": groupID,
	})
}

func (r *postgresRepository) GetAllActionsForUser(ctx context.Context, userID uuid.UUID) ([]model.AuthorizedActionDTO, error) {
	return getMany[model.AuthorizedActionDTO](ctx, r.conn(ctx), getAuthorizedActionsForUserAndGroupsSQL, pgx.NamedArgs{
		"user_id": userID,
	})
}

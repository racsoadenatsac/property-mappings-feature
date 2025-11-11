package service

import (
	"context"
	"errors"
	"time"

	"iqnect.ai/api/internal/model"
	"iqnect.ai/api/internal/service/dto"

	"github.com/google/uuid"
	"iqnect.ai/api/internal"
	"iqnect.ai/api/internal/authz"
	"iqnect.ai/api/internal/mergeutil"

	"iqnect.ai/api/internal/repository"
)

type UserService struct {
	repo repository.EntitiesRepository
}

// NewUserService Creates a new service layer object responsible with managing user data.
func NewUserService(repo repository.EntitiesRepository) *UserService {
	return &UserService{
		repo: repo,
	}
}

// GetUser retrieves the user from the repository that matches the tenantId and userId.
func (s *UserService) GetUser(ctx context.Context, userID uuid.UUID) (*dto.UserResponse, dto.ProblemError) {
	log := internal.GetLoggerFromContext(ctx)
	log.Debug("Retrieving user with: ", "userId", userID)

	principal := internal.GetPrincipalFromContext(ctx)

	// Build out a filter query to ensure that the user is only able to retrieve data for their tenant.
	query := model.Query{
		Filters: &model.GroupFilter{
			Type: "AND",
			Conditions: []model.QueryFilter{
				&model.ValueFilter{Field: "tenant_id", Type: "EQ", Value: principal.TenantID},
				&model.ValueFilter{Field: "id", Type: "EQ", Value: userID},
			}}}

	// Retrieve the user from the repository.
	repoUsers, err := s.repo.GetAllUsers(ctx, query)
	if err != nil {
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to retrieve user")
	}
	if len(repoUsers) == 0 {
		return nil, dto.Error404NotFound("User not found")
	}
	// Ensure that the user has permission to read the user.
	if err := principal.AssertCanDoAction(authz.EntityRead, authz.Entity{
		ID:       repoUsers[0].ID.String(),
		Type:     authz.UserEntity,
		TenantID: repoUsers[0].TenantID,
	}, log); err != nil {
		return nil, dto.Error404NotFound("User not found")
	}

	return &dto.UserResponse{
		ID:          repoUsers[0].ID,
		TenantID:    repoUsers[0].TenantID,
		SSOID:       repoUsers[0].SSOID,
		DisplayName: repoUsers[0].DisplayName,
		Email:       repoUsers[0].Email,
		State:       repoUsers[0].State,
		CreatedOn:   repoUsers[0].CreatedOn,
		ModifiedOn:  repoUsers[0].ModifiedOn,
		CreatedBy:   repoUsers[0].CreatedBy,
		ModifiedBy:  repoUsers[0].ModifiedBy,
		LastLoginOn: repoUsers[0].LastLoginOn,
	}, nil
}

// ListUsers retrieves all users from the repository that match the tenantId.
func (s *UserService) ListUsers(ctx context.Context, tenantID uuid.UUID, offset, limit int32) ([]dto.UserResponse, dto.ProblemError) {
	log := internal.GetLoggerFromContext(ctx)
	log.Debug("Retrieving all users for tenant: ", "tenantID", tenantID)
	principal := internal.GetPrincipalFromContext(ctx)

	// Retrieve the users from the repository.
	repoUsers, err := s.repo.GetAllUsersForTenant(ctx, tenantID, offset, limit)

	if err != nil {
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to retrieve users", err)

	}

	// Build the user response objects.
	var users []dto.UserResponse
	for _, repoUser := range repoUsers {
		// Skip over users that the principal does not have permission to read.
		if err := principal.AssertCanDoAction(authz.EntityRead, authz.Entity{
			ID:       repoUser.ID.String(),
			Type:     authz.UserEntity,
			TenantID: repoUser.TenantID,
		}, log); err != nil {
			continue
		}
		users = append(users, dto.UserResponse{
			ID:          repoUser.ID,
			TenantID:    repoUser.TenantID,
			SSOID:       repoUser.SSOID,
			DisplayName: repoUser.DisplayName,
			Email:       repoUser.Email,
			State:       repoUser.State,
			CreatedOn:   repoUser.CreatedOn,
			ModifiedOn:  repoUser.ModifiedOn,
			CreatedBy:   repoUser.CreatedBy,
			ModifiedBy:  repoUser.ModifiedBy,
			LastLoginOn: repoUser.LastLoginOn,
		})
	}
	return users, nil
}

func (s *UserService) UpdateUser(ctx context.Context, userID uuid.UUID, user *dto.UpdateUserRequest) dto.ProblemError {
	log := internal.GetLoggerFromContext(ctx)
	log.Debug("Updating user with request", "user", user)

	// Retrieve the principal from the context, as we need to know who is updating the user.
	principal := internal.GetPrincipalFromContext(ctx)

	// Retrieve the user from the repository, to validate that the user exists and is in the same tenant.
	repoUser, err := s.repo.GetUser(ctx, userID)
	if err != nil {
		log.Warn("Failed to retrieve user", "error", err)
		if errors.Is(err, repository.ErrNotExist) {
			return dto.Error404NotFound("User not found", err)
		} else {
			return dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to retrieve user", err)
		}
	}
	// Validate that the user has the required permissions to update the user
	if err := principal.AssertCanDoAction(authz.EntityUpdate, authz.Entity{
		ID:       userID.String(),
		Type:     authz.UserEntity,
		TenantID: repoUser.TenantID,
	}, log); err != nil {
		return err
	}

	updateUser := &model.UserUpdateDTO{
		ID:          repoUser.ID,
		SSOID:       repoUser.SSOID,
		DisplayName: repoUser.DisplayName,
		Email:       repoUser.Email,
		State:       repoUser.State,
		Settings:    repoUser.Settings,
		ModifiedBy:  principal.UserID,
	}

	if err := mergeutil.ApplyPatch(updateUser, user); err != nil {
		log.Warn("Failed to apply user patch", "error", err)
		return dto.Error500InternalServerError(dto.ErrorParserType, "Failed to update user", err)
	}

	err = s.repo.UpdateUser(ctx, updateUser)
	if err != nil {
		log.Warn("Failed to update user", "error", err)
		return dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to update user", err)
	}
	return nil
}

func (s *UserService) CreateUser(ctx context.Context, user *dto.NewUserRequest) (*dto.UserResponse, dto.ProblemError) {
	log := internal.GetLoggerFromContext(ctx)
	log.Debug("Creating new user with request", "user", user)

	// Retrieve the principal from the context, as we need to know who is creating the user.
	principal := internal.GetPrincipalFromContext(ctx)

	// Validate that the user has the required permissions to update the user
	if err := principal.AssertCanDoAction(authz.EntityCreate, authz.Entity{
		Type:     authz.UserEntity,
		TenantID: principal.TenantID,
	}, log); err != nil {
		return nil, err
	}

	repoUser := &model.UserCreateDTO{
		ID: uuid.New(),
		// Ensure that the tenant ID is set to the principal's tenant ID.
		TenantID:    principal.TenantID,
		SSOID:       user.SSOID,
		DisplayName: user.DisplayName,
		Email:       user.Email,
		State:       user.State,
		CreatedBy:   principal.UserID,
		Settings:    model.NewDefaultUserSettings(),
	}
	err := s.repo.WithinTransaction(ctx, func(tranContext context.Context) error {
		// Create the user in the repository.
		err := s.repo.CreateUser(tranContext, repoUser)
		if err != nil {
			log.Warn("Failed to create user", "error", err)
			return dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to create user", err)
		}
		err = s.repo.AddEveryoneGroupMember(tranContext, principal.TenantID, repoUser.ID)
		if err != nil {
			log.Warn("Failed to add user to everyone group", "error", err)
			return dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to create user", err)
		}
		// Now grant the user that just created the entity the required permissions to manage it.
		authActions, err := s.repo.CreateAndGetAuthorizedActions(tranContext, model.NewManageAuthorizedActionCreateDTO(
			repoUser.TenantID.String(), principal.UserID, authz.UserEntity, repoUser.ID.String()))
		if err != nil {
			log.Error("Failed to create entity authorized action", "error", err)
			return dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to create entity authorized action", err)
		}
		// Refresh the principal authorized actions, as the user now has the required permissions to manage the entity.
		principal.UpdateAuthorizedActions(authActions)
		return nil
	})
	if err != nil {
		// if the error is a StatusError, it means that the transaction has already been rolled back.
		var problemError dto.ProblemError
		if errors.As(err, &problemError) {
			return nil, problemError
		} else {
			return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to create tenant", err)
		}
	}
	// Return the user response object.
	return s.GetUser(ctx, repoUser.ID)
}
func (s *UserService) CreateUsersBulk(ctx context.Context, req *dto.UserBulkRequestCreationDTO) (*dto.UserBulkResultUploadDTO, dto.ProblemError) {
	log := internal.GetLoggerFromContext(ctx)
	log.Debug("Starting bulk user creation", "user_count", len(req.Users))

	principal := internal.GetPrincipalFromContext(ctx)

	// Validate permissions for bulk user creation.
	if err := principal.AssertCanDoAction(authz.EntityCreate, authz.Entity{
		Type:     authz.UserEntity,
		TenantID: principal.TenantID,
	}, log); err != nil {
		return nil, err
	}

	result := dto.UserBulkResultUploadDTO{
		Success: make([]dto.UserResponse, 0),
		Failed:  make([]dto.UserBulkResultErrorUploadDTO, 0),
	}
	var userModels []model.UserCreateDTO
	createdOn := time.Now()

	// Prepare user models for the repository
	for _, userReq := range req.Users {
		userID := uuid.New()

		user := model.UserCreateDTO{
			ID:          userID,
			DisplayName: userReq.DisplayName,
			SSOID:       userReq.SSOID,
			Email:       userReq.Email,
			State:       userReq.State,
			CreatedBy:   principal.UserID,
			TenantID:    principal.TenantID,
			Settings:    model.NewDefaultUserSettings(),
		}
		userModels = append(userModels, user)
	}

	// Call the repository layer to insert all users in a single statement
	dbResult := s.repo.CreateUsersBulk(ctx, userModels)

	// For every user that was created successfully, add the user to the "everyone" group
	for _, user := range dbResult {
		if user.Error == nil {
			err := s.repo.AddEveryoneGroupMember(ctx, principal.TenantID, user.ID)
			if err != nil {
				log.Warn("Failed to add user to everyone group", "error", err)
				user.Error = err

				// Then remove the user from the repository
				err = s.repo.DeleteUser(ctx, user.ID)
				if err != nil {
					log.Warn("Failed to delete user after failing to add to everyone group", "error", err)
				}
			}
		}
	}

	// Process dbResult to separate successes and failures based on the Error field
	for _, userResult := range dbResult {
		if userResult.Error == nil {
			// Append to Success if no error
			successResponse := dto.UserResponse{
				ID:          userResult.ID,
				SSOID:       userResult.SSOID,
				TenantID:    principal.TenantID,
				DisplayName: userResult.DisplayName,
				Email:       userResult.Email,
				State:       userResult.State,
				CreatedOn:   createdOn,
				ModifiedOn:  createdOn,
				CreatedBy:   model.UserReference{ID: principal.UserID},
				ModifiedBy:  model.UserReference{ID: principal.UserID},
			}
			result.Success = append(result.Success, successResponse)
		} else {
			// Append to Failed if there's an error
			result.Failed = append(result.Failed, dto.UserBulkResultErrorUploadDTO{
				Request: dto.NewUserRequest{
					SSOID:       userResult.SSOID,
					DisplayName: userResult.DisplayName,
					Email:       userResult.Email,
					State:       userResult.State,
				},
				Error: userResult.Error.Error(),
			})
		}
	}

	log.Debug("Bulk user creation completed", "success_count", len(result.Success), "failed_count", len(result.Failed))
	return &result, nil
}

// DisableUser deletes the user from the repository that matches the userID.
func (s *UserService) DisableUser(ctx context.Context, userID uuid.UUID) dto.ProblemError {
	log := internal.GetLoggerFromContext(ctx)
	// Retrieve the principal from the context, as we need to know who is deleting the user.
	principal := internal.GetPrincipalFromContext(ctx)
	// Retrieve the user from the repository, to validate that the user exists and is in the same tenant.
	repoUser, err := s.repo.GetUser(ctx, userID)
	if err != nil {
		log.Warn("Failed to retrieve user", "error", err)
		if errors.Is(err, repository.ErrNotExist) {
			return dto.Error404NotFound("User not found", err)
		} else {
			return dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to retrieve user", err)
		}
	}
	// Validate that the user has the required permissions to update the user
	if err := principal.AssertCanDoAction(authz.UserDisable, authz.Entity{
		ID:       userID.String(),
		Type:     authz.UserEntity,
		TenantID: repoUser.TenantID,
	}, log); err != nil {
		return err
	}
	log.Debug("Disable an existing user", "userId", userID)
	// Delete the user in the repository.
	err = s.repo.UpdateUser(ctx,
		&model.UserUpdateDTO{
			ID:          userID,
			SSOID:       repoUser.SSOID,
			DisplayName: repoUser.DisplayName,
			Email:       repoUser.Email,
			State:       model.UserStateDisabled,
			ModifiedBy:  principal.UserID,
		})
	if err != nil {
		log.Warn("Failed to disable user", "error", err)
		return dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to delete user")
	}
	return nil
}

// GetAllUsers retrieves all users from the repository that match a given query
func (s *UserService) GetAllUsers(ctx context.Context, query model.Query) ([]dto.UserResponse, dto.ProblemError) {
	log := internal.GetLoggerFromContext(ctx)
	log.Debug("Retrieving users with query", "query", query)

	// Add the tenant ID to the query, to ensure that the user is only able to retrieve data for their tenant.
	principal := internal.GetPrincipalFromContext(ctx)
	query.Filters = &model.GroupFilter{
		Type: "AND",
		Conditions: []model.QueryFilter{
			&model.ValueFilter{Field: "tenant_id", Type: "EQ", Value: principal.TenantID},
			query.Filters,
		},
	}

	// Retrieve the users from the repository.
	repoUsers, err := s.repo.GetAllUsers(ctx, query)
	if err != nil {
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to retrieve users", err)
	}

	// Build the user response objects.
	users := make([]dto.UserResponse, 0)
	for _, repoUser := range repoUsers {
		// Ensure that the user has permission to read the user.
		if err := principal.AssertCanDoAction(authz.EntityRead, authz.Entity{
			ID:       repoUser.ID.String(),
			Type:     authz.UserEntity,
			TenantID: repoUser.TenantID,
		}, log); err != nil {
			continue
		}
		users = append(users, dto.UserResponse{
			ID:          repoUser.ID,
			TenantID:    repoUser.TenantID,
			SSOID:       repoUser.SSOID,
			DisplayName: repoUser.DisplayName,
			Email:       repoUser.Email,
			State:       repoUser.State,
			CreatedOn:   repoUser.CreatedOn,
			ModifiedOn:  repoUser.ModifiedOn,
			CreatedBy:   repoUser.CreatedBy,
			ModifiedBy:  repoUser.ModifiedBy,
			LastLoginOn: repoUser.LastLoginOn,
		})
	}
	return users, nil
}

func (s *UserService) GetUserSettings(ctx context.Context, userID uuid.UUID) (model.UserSettings, dto.ProblemError) {
	log := internal.GetLoggerFromContext(ctx, "function", "GetUserSettings")
	principal := internal.GetPrincipalFromContext(ctx)

	user, err := s.repo.GetUser(ctx, userID)
	if err != nil {
		log.Warn("Failed to retrieve user", "error", err)
		if errors.Is(err, repository.ErrNotExist) {
			return nil, dto.Error404NotFound("User not found", err)
		}
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to retrieve user", err)
	}

	if err := principal.AssertCanDoAction(authz.EntityRead, authz.Entity{
		ID:       user.ID.String(),
		Type:     authz.UserEntity,
		TenantID: user.TenantID,
	}, log); err != nil {
		return nil, err
	}

	return user.Settings, nil
}

func (s *UserService) UpdateUserSettings(ctx context.Context, userID uuid.UUID, changes map[string]interface{}) (model.UserSettings, dto.ProblemError) {
	log := internal.GetLoggerFromContext(ctx, "function", "UpdateUserSettings")
	principal := internal.GetPrincipalFromContext(ctx)

	user, err := s.repo.GetUser(ctx, userID)
	if err != nil {
		log.Warn("Failed to retrieve user", "error", err)
		if errors.Is(err, repository.ErrNotExist) {
			return nil, dto.Error404NotFound("User not found", err)
		}
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to retrieve user", err)
	}

	if err := principal.AssertCanDoAction(authz.EntityUpdate, authz.Entity{
		ID:       user.ID.String(),
		Type:     authz.UserEntity,
		TenantID: user.TenantID,
	}, log); err != nil {
		return nil, err
	}

	if changes == nil {
		changes = make(map[string]interface{})
	}

	if err := mergeutil.Merge(&user.Settings, changes); err != nil {
		log.Error("Failed to merge user settings", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorEmptyType, "Failed to update settings", err)
	}

	update := &model.UserUpdateDTO{
		ID:          user.ID,
		SSOID:       user.SSOID,
		DisplayName: user.DisplayName,
		Email:       user.Email,
		State:       user.State,
		ModifiedBy:  principal.UserID,
		Settings:    user.Settings,
	}

	if err := s.repo.UpdateUser(ctx, update); err != nil {
		log.Error("Failed to update user settings", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to update settings", err)
	}

	return user.Settings, nil
}

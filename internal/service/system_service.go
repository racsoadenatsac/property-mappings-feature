package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/go-playground/validator/v10"
	"iqnect.ai/api/internal/authz"
	"iqnect.ai/api/internal/mergeutil"
	"iqnect.ai/api/internal/model"
	"iqnect.ai/api/internal/service/dto"

	"github.com/google/uuid"
	"iqnect.ai/api/internal"
	"iqnect.ai/api/internal/crypto"
	"iqnect.ai/api/internal/repository"
)

type SystemService struct {
	repo      repository.EntitiesRepository
	crypto    crypto.Encryptor
	validator validator.Validate
}

func NewSystemService(crypto crypto.Encryptor, repo repository.EntitiesRepository) *SystemService {
	return &SystemService{
		repo:      repo,
		crypto:    crypto,
		validator: *internal.GetValidate(),
	}
}

func (s *SystemService) GetSystem(ctx context.Context, systemId uuid.UUID) (*dto.SystemResponse, dto.ProblemError) {
	log := internal.GetLoggerFromContext(ctx)
	log.Debug("Getting system with ID", "systemId", systemId)
	principal := internal.GetPrincipalFromContext(ctx)

	system, err := s.repo.GetSystem(ctx, systemId)
	if err != nil {
		if errors.Is(err, repository.ErrNotExist) {
			return nil, dto.Error404NotFound("System not found")
		}
		log.Error("Failed to get system", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to get system", err)
	}

	// Validate that the user has the required permissions to read the system.
	if err := principal.AssertCanDoAction(authz.EntityRead, authz.Entity{
		ID:       system.ID.String(),
		Type:     authz.SystemEntity,
		TenantID: system.TenantID,
	}, log); err != nil {
		return nil, dto.Error404NotFound("System not found")
	}

	systemResponse, perr := dto.NewSystemResponse(*system)
	if perr != nil {
		log.Error("Failed to create system response", "error", err)
		return nil, perr
	}

	return systemResponse, nil
}

// GetSystemConfiguration retrieves the configuration for a system.
// todo: note that this returns something in the repository model, but we need to figure out how to design it.
func (s *SystemService) GetSystemConfiguration(ctx context.Context, systemId uuid.UUID) (*model.SystemConfig, dto.ProblemError) {
	log := internal.GetLoggerFromContext(ctx)
	log.Debug("Getting system configuration with ID", "systemId", systemId)
	principal := internal.GetPrincipalFromContext(ctx)

	system, err := s.repo.GetSystem(ctx, systemId)
	if err != nil {
		log.Error("Failed to get system config", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to get system config", err)
	}

	// Validate that the user has the required permissions to login or read into the system
	if err := principal.AssertCanDoAnyAction([]authz.ActionType{authz.SystemLogin, authz.EntityRead}, authz.Entity{
		ID:       system.ID.String(),
		Type:     authz.SystemEntity,
		TenantID: system.TenantID,
	}, log); err != nil {
		return nil, dto.Error404NotFound("System not found")
	}

	systemConfig, err := system.GetConfig()
	if err != nil {
		log.Error("Failed to get system config", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to get system config", err)
	}

	return &systemConfig, nil
}

// GetSystemIntegrationCredentials retrieves the integration credentials for a system (the oauth2 client credentials)
func (s *SystemService) GetSystemIntegrationCredentials(ctx context.Context, systemId uuid.UUID) (*dto.SystemIntegrationCredentials, dto.ProblemError) {
	log := internal.GetLoggerFromContext(ctx)
	log.Debug("Getting system configuration with ID", "systemId", systemId)
	principal := internal.GetPrincipalFromContext(ctx)

	system, err := s.repo.GetSystem(ctx, systemId)
	if err != nil {
		log.Error("Failed to get system config", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to get system config", err)
	}

	// Validate that the user has the required permissions to read the system integration credentials
	if err := principal.AssertCanDoAction(authz.SystemReadIntegrationCredentials, authz.Entity{
		ID:       system.ID.String(),
		Type:     authz.SystemEntity,
		TenantID: system.TenantID,
	}, log); err != nil {
		return nil, dto.Error404NotFound("System not found")
	}

	clientInfo, err := s.repo.GetByID(ctx, systemId.String())
	if err != nil {
		log.Error("Failed to get system integration credentials", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to get system integration credentials", err)
	}

	return &dto.SystemIntegrationCredentials{
		ClientID:     clientInfo.GetID(),
		ClientSecret: clientInfo.GetSecret(),
	}, nil
}

func (s *SystemService) CreateSystem(ctx context.Context, req *dto.CreateSystemRequest) (*dto.SystemResponse, dto.ProblemError) {
	log := internal.GetLoggerFromContext(ctx)
	log.Debug("Creating system with request", "system", req)
	principal := internal.GetPrincipalFromContext(ctx)

	// Validate that the user has the required permissions
	if err := principal.AssertCanDoAction(authz.EntityCreate, authz.Entity{
		Type:     authz.SystemEntity,
		TenantID: principal.TenantID,
	}, log); err != nil {
		return nil, err
	}

	err := req.Credentials.Encrypt(ctx, s.crypto)
	if err != nil {
		log.Error("Failed to encrypt credentials", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorMarshalType, "Failed to encrypt credentials", err)
	}
	encryptedCredentialsBytes, err := json.Marshal(req.Credentials)
	if err != nil {
		log.Error("Failed to marshal encrypted credentials", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorMarshalType, "Failed to marshal encrypted credentials", err)
	}

	config, err := json.Marshal(req.Config)
	if err != nil {
		log.Error("Failed to marshal system config", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorMarshalType, "Failed to marshal system config", err)
	}

	system := &model.System{
		ID:              uuid.New(),
		Name:            req.Name,
		TenantID:        principal.TenantID,
		AllowedOrigins:  req.AllowedOrigins,
		Software:        req.Software,
		SoftwareVersion: req.SoftwareVersion,
		Config:          config,
		Credentials:     encryptedCredentialsBytes,
		CreatedBy:       model.UserReference{ID: principal.UserID},
		ModifiedBy:      model.UserReference{ID: principal.UserID},
	}

	// Create the system and the OAuth client for that system in a transaction
	err = s.repo.WithinTransaction(ctx, func(tranContext context.Context) error {
		err = s.repo.CreateSystem(tranContext, system)
		if err != nil {
			log.Error("Failed to create system", "error", err)
			return dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to create system", err)
		}

		ssoID := fmt.Sprintf("system-integration-user-%s", system.ID.String())
		// Now that the tenant has been created, create a system user that is going to be used for system integrations.
		user := &model.UserCreateDTO{
			ID:          uuid.New(),
			TenantID:    system.TenantID,
			SSOID:       ssoID,
			DisplayName: "System Integration User - " + system.Name,
			Email:       fmt.Sprintf("system-%s@iqnect.com", system.ID.String()),
			State:       model.UserStateEnabled,
			CreatedBy:   principal.UserID,
			Settings:    model.NewDefaultUserSettings(),
		}
		err = s.repo.CreateUser(tranContext, user)
		if err != nil {
			log.Error("Failed to create tenant system user", "error", err)
			return dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to create tenant system user", err)
		}
		// Grant the system user the required permissions to index and analyze data
		err = s.repo.CreateAuthorizedAction(tranContext, &model.AuthorizedActionCreateDTO{
			ID:         uuid.New(),
			TenantID:   system.TenantID.String(),
			UserID:     &user.ID,
			GroupID:    nil,
			Action:     authz.SystemAIIndex,
			EntityType: authz.SystemEntity.String(),
			EntityID:   system.ID.String(),
			CreatedBy:  principal.UserID,
			ExpiresOn:  nil,
		})
		if err != nil {
			log.Error("Failed to create system authorized action", "error", err)
			return dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to create system authorized action", err)
		}

		// Create an OAuth client for the system
		client := model.OAuth2Client{
			TenantID:  system.TenantID,
			ID:        system.ID.String(),
			Name:      fmt.Sprintf("System %s OAuth Client", system.Name),
			SystemID:  &system.ID,
			CreatedBy: model.UserReference{ID: principal.UserID},
			CreatedOn: time.Now(),
			Public:    false,
			Secret:    uuid.NewString(),
			UserID:    &user.ID,
		}
		err = s.repo.CreateOAuthClient(tranContext, client)
		if err != nil {
			log.Error("Failed to create OAuth client", "error", err)
			return dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to create OAuth client", err)
		}
		// Now grant the user that just created the system the required permissions to manage that system.
		err = s.repo.CreateAuthorizedAction(tranContext, model.NewManageAuthorizedActionCreateDTO(
			system.TenantID.String(), principal.UserID, authz.SystemEntity, system.ID.String()))
		if err != nil {
			log.Error("Failed to create system authorized action", "error", err)
			return dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to create system authorized action", err)
		}
		// Now create a new user group whose members will be able to use IQNECT from within the system.
		group := &model.GroupCreateDTO{
			// inherit the id from the system, it's already unique
			ID:        system.ID,
			TenantID:  system.TenantID,
			CreatedBy: principal.UserID,
			Name:      fmt.Sprintf("System %s Users", system.Name),
		}
		err = s.repo.CreateGroup(tranContext, group)
		if err != nil {
			log.Error("Failed to create system group", "error", err)
			return dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to create system group", err)
		}
		// Create all the permissions for the group to be able to use IQNECT from within the system.
		actions := s.systemGroupAuthorizedActions(*system, *group)
		for _, action := range actions {
			err = s.repo.CreateAuthorizedAction(tranContext, &action)
			if err != nil {
				log.Error("Failed to create system group authorized action", "error", err)
				return dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to create system group authorized action", err)
			}
		}
		// Refresh the principal authorized actions, as the user now has the required permissions to manage the system.
		authActions, err := s.repo.GetAllActionsForUser(tranContext, principal.UserID)
		if err != nil {
			return dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to get authorized actions", err)
		}
		principal.UpdateAuthorizedActions(authActions)

		return nil
	})
	if err != nil {
		// if the error is a StatusError, it means that the transaction has already been rolled back.
		var problemError dto.ProblemError
		if errors.As(err, &problemError) {
			return nil, problemError
		} else {
			return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to create System", err)
		}
	}

	// Note the use of the original context, not the transaction context, as that is already committed
	return s.GetSystem(ctx, system.ID)
}

func (s *SystemService) UpdateSystem(ctx context.Context, systemId uuid.UUID, req *dto.UpdateSystemRequest) (*dto.SystemResponse, dto.ProblemError) {
	log := internal.GetLoggerFromContext(ctx)
	// prevent logging credentials by removing them from the request before logging
	reqCopy := *req
	reqCopy.Credentials = nil
	log.Debug("Updating system with request", "systemId", systemId, "system", reqCopy)
	principal := internal.GetPrincipalFromContext(ctx)

	system, err := s.repo.GetSystem(ctx, systemId)
	if err != nil {
		if errors.Is(err, repository.ErrNotExist) {
			return nil, dto.Error404NotFound("System not found")
		}
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to retrieve system")
	}

	// Validate that the user has the required permissions to update the system.
	if err := principal.AssertCanDoAction(authz.EntityUpdate, authz.Entity{
		ID:       system.ID.String(),
		Type:     authz.SystemEntity,
		TenantID: system.TenantID,
	}, log); err != nil {
		return nil, err
	}

	// Update simple fields using the patch helper.
	if err := mergeutil.ApplyPatch(system, struct {
		Name            *string                `json:"name,omitempty"`
		AllowedOrigins  *[]string              `json:"allowed_origins,omitempty"`
		Software        *model.SupportedSystem `json:"software,omitempty"`
		SoftwareVersion *string                `json:"software_version,omitempty"`
	}{
		Name:            req.Name,
		AllowedOrigins:  req.AllowedOrigins,
		Software:        req.Software,
		SoftwareVersion: req.SoftwareVersion,
	}); err != nil {
		log.Error("Failed to apply system patch", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorParserType, "Failed to update system", err)
	}
	if req.Config != nil {
		switch system.Software {
		case model.SupportedSystemCodebeamer:
			// Validate that the config is a valid JSON
			var config model.CodebeamerConfig
			err := json.Unmarshal(req.Config, &config)
			if err != nil {
				log.Error("Failed to unmarshal codebeamer config", "error", err)
				return nil, dto.Error500InternalServerError(dto.ErrorMarshalType, "Failed to unmarshal codebeamer config", err)
			}
			err = s.validator.Struct(config)
			if err != nil {
				log.Error("Failed to unmarshal codebeamer config", "error", err)
				return nil, dto.Error500InternalServerError(dto.ErrorMarshalType, "Failed to unmarshal codebeamer config", err)
			}
			// Now apply it on the system
			system.Config = req.Config
		}
	}
	if req.Credentials != nil {
		switch system.Software {
		case model.SupportedSystemCodebeamer:
			// Validate that the credentials is a valid JSON
			var credentials model.CodebeamerCredentials
			err := json.Unmarshal(req.Credentials, &credentials)
			if err != nil {
				log.Error("Failed to unmarshal codebeamer credentials", "error", err)
				return nil, dto.Error500InternalServerError(dto.ErrorMarshalType, "Failed to unmarshal codebeamer credentials", err)
			}
			err = s.validator.Struct(credentials)
			if err != nil {
				log.Error("Failed to unmarshal codebeamer credentials", "error", err)
				return nil, dto.Error500InternalServerError(dto.ErrorMarshalType, "Failed to unmarshal codebeamer credentials", err)
			}
			err = credentials.Encrypt(ctx, s.crypto)
			if err != nil {
				log.Error("Failed to encrypt credentials", "error", err)
				return nil, dto.Error500InternalServerError(dto.ErrorMarshalType, "Failed to encrypt credentials", err)
			}
			encryptedCredentialsBytes, err := json.Marshal(req.Credentials)
			if err != nil {
				log.Error("Failed to marshal encrypted credentials", "error", err)
				return nil, dto.Error500InternalServerError(dto.ErrorMarshalType, "Failed to marshal encrypted credentials", err)
			}
			system.Credentials = encryptedCredentialsBytes
		}

	}
	// Update the modified by field
	system.ModifiedBy = model.UserReference{ID: principal.UserID}
	system.ModifiedOn = time.Now()

	err = s.repo.UpdateSystem(ctx, system)
	if err != nil {
		log.Error("Failed to update system", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to update system", err)
	}

	return s.GetSystem(ctx, system.ID)
}

func (s *SystemService) DeleteSystem(ctx context.Context, systemId uuid.UUID) dto.ProblemError {
	log := internal.GetLoggerFromContext(ctx)
	log.Debug("Deleting system with ID", "systemId", systemId)
	principal := internal.GetPrincipalFromContext(ctx)

	system, err := s.repo.GetSystem(ctx, systemId)
	if err != nil {
		if errors.Is(err, repository.ErrNotExist) {
			return dto.Error404NotFound("System not found")
		}
		return dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to retrieve system")
	}

	// Validate that the user has the required permissions to update the system.
	if err := principal.AssertCanDoAction(authz.EntityDelete, authz.Entity{
		ID:       system.ID.String(),
		Type:     authz.SystemEntity,
		TenantID: system.TenantID,
	}, log); err != nil {
		return err
	}

	err = s.repo.WithinTransaction(ctx, func(tranContext context.Context) error {
		err = s.repo.DeleteSystem(tranContext, systemId)
		if err != nil {
			log.Error("Failed to delete system", "error", err)
			return dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to delete system", err)
		}
		// Delete the system user that was created for system integrations
		user, err := s.repo.GetUserForTenantWithSSO(tranContext, system.TenantID, fmt.Sprintf("system-integration-user-%s", systemId.String()))
		if err != nil {
			log.Error("Failed to get system user", "error", err)
			return dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to get system user", err)
		}
		err = s.repo.DeleteUser(tranContext, user.ID)
		if err != nil {
			log.Error("Failed to delete system user", "error", err)
			return dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to delete system user", err)
		}

		return nil
	})
	if err != nil {
		// if the error is a StatusError, it means that the transaction has already been rolled back.
		var problemError dto.ProblemError
		if errors.As(err, &problemError) {
			return problemError
		} else {
			return dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to create System", err)
		}
	}

	return nil
}

func (s *SystemService) GetSystems(ctx context.Context, query model.Query) ([]dto.SystemResponse, dto.ProblemError) {
	log := internal.GetLoggerFromContext(ctx)
	log.Debug("Getting systems with query", "query", query)
	principal := internal.GetPrincipalFromContext(ctx)

	systems, err := s.repo.GetAllSystems(ctx, query)
	if err != nil {
		log.Error("Failed to get systems", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to get systems", err)
	}

	responses := make([]dto.SystemResponse, 0, len(systems))
	for _, system := range systems {
		// Validate that the user has the required permissions to read the system.
		if err := principal.AssertCanDoAction(authz.EntityRead, authz.Entity{
			ID:       system.ID.String(),
			Type:     authz.SystemEntity,
			TenantID: system.TenantID,
		}, log); err != nil {
			continue
		}
		systemResponse, err := dto.NewSystemResponse(system)
		if err != nil {
			log.Error("Failed to create system response", "error", err)
			return nil, err
		}
		responses = append(responses, *systemResponse)
	}

	return responses, nil
}

// IsOriginAllowed checks if the provided origin is allowed (present anywhere in the allowed origins list)
func (s *SystemService) IsOriginAllowed(ctx context.Context, origin string) bool {
	log := internal.GetLoggerFromContext(ctx)
	found, err := s.repo.IsSystemOriginAllowed(ctx, origin)
	if err != nil {
		log.Error("Failed to check if origin is allowed", "error", err)
		return false
	}
	return found
}

// systemGroupAuthorizedActions returns the authorized actions that a user must have in use IQNECT from within the system.
func (s *SystemService) systemGroupAuthorizedActions(system model.System, group model.GroupCreateDTO) []model.AuthorizedActionCreateDTO {
	// The list of all systemActions that a user must have to use IQNECT from within the system.
	systemActions := []authz.ActionType{authz.EntityRead, authz.SystemLogin, authz.SystemAIAnalyze, authz.SystemAIDecompose, authz.SystemAIRefactor, authz.SystemAISemanticSearch, authz.SystemAIIndex}
	// transform the systemActions into authorized systemActions
	authorizedActions := make([]model.AuthorizedActionCreateDTO, len(systemActions))
	for i, action := range systemActions {
		authorizedActions[i] = model.AuthorizedActionCreateDTO{
			ID:         uuid.New(),
			TenantID:   system.TenantID.String(),
			UserID:     nil,
			GroupID:    &group.ID,
			Action:     string(action),
			EntityType: authz.SystemEntity.String(),
			EntityID:   system.ID.String(),
			CreatedBy:  system.CreatedBy.ID,
			ExpiresOn:  nil,
		}
	}
	// Also grant the user permissions to create, read and update projects within the tenant
	projectActions := []authz.ActionType{authz.EntityRead, authz.EntityUpdate, authz.EntityCreate, authz.ProjectMetrics}
	for _, action := range projectActions {
		authorizedActions = append(authorizedActions, model.AuthorizedActionCreateDTO{
			ID:         uuid.New(),
			TenantID:   system.TenantID.String(),
			UserID:     nil,
			GroupID:    &group.ID,
			Action:     string(action),
			EntityType: authz.ProjectEntity.String(),
			EntityID:   "*",
			CreatedBy:  system.CreatedBy.ID,
			ExpiresOn:  nil,
		})
	}
	// Also grant the user permissions to create, read and update document tasks within the tenant
	taskActions := []authz.ActionType{authz.EntityRead, authz.EntityCreate}
	for _, action := range taskActions {
		authorizedActions = append(authorizedActions, model.AuthorizedActionCreateDTO{
			ID:         uuid.New(),
			TenantID:   system.TenantID.String(),
			UserID:     nil,
			GroupID:    &group.ID,
			Action:     string(action),
			EntityType: authz.DocumentTaskEntity.String(),
			EntityID:   "*",
			CreatedBy:  system.CreatedBy.ID,
			ExpiresOn:  nil,
		})
	}

	return authorizedActions
}

package service

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"math/big"
	"reflect"
	"strings"
	"time"

	"github.com/xuri/excelize/v2"
	"iqnect.ai/api/internal/authz"
	"iqnect.ai/api/internal/email"
	"iqnect.ai/api/internal/mergeutil"
	"iqnect.ai/api/internal/model"
	"iqnect.ai/api/internal/service/dto"

	"github.com/google/uuid"
	"iqnect.ai/api/internal"
	"iqnect.ai/api/internal/crypto"
	"iqnect.ai/api/internal/repository"
)

type TenantService struct {
	repo        repository.EntitiesRepository
	crypto      crypto.Encryptor
	emailSender email.Sender
}

func NewTenantService(crypto crypto.Encryptor, emailSender email.Sender, repo repository.EntitiesRepository) *TenantService {
	return &TenantService{
		repo:        repo,
		crypto:      crypto,
		emailSender: emailSender,
	}
}

func (s *TenantService) GetAllTenants(ctx context.Context, query model.Query) ([]dto.TenantResponse, dto.ProblemError) {
	log := internal.GetLoggerFromContext(ctx)
	log.Debug("Retrieving all tenants with query: ", "query", query)
	principal := internal.GetPrincipalFromContext(ctx)

	tenants, err := s.repo.GetAllTenants(ctx, query)
	if err != nil {
		log.Error("Failed to retrieve tenants", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to retrieve tenants")
	}

	tenantResponses := make([]dto.TenantResponse, 0, len(tenants))
	for _, tenant := range tenants {
		// Validate that the user has the required permissions to read the tenant.
		if err := principal.AssertCanDoAction(authz.EntityRead, authz.Entity{
			ID:       tenant.ID.String(),
			Type:     authz.TenantEntity,
			TenantID: tenant.ID,
		}, log); err != nil {
			continue
		}
		tenantResponses = append(tenantResponses, dto.TenantResponse{
			ID:              tenant.ID,
			Name:            tenant.Name,
			Logo:            tenant.Logo,
			SSOEmailDomains: tenant.SSOEmailDomains,
			CreatedOn:       tenant.CreatedOn,
			ExpiresOn:       tenant.ExpiresOn,
			ModifiedOn:      tenant.ModifiedOn,
			CreatedBy:       tenant.CreatedBy,
			ModifiedBy:      tenant.ModifiedBy,
			State:           tenant.State,
			AutoCreateUsers: tenant.AutoCreateUsers,
		})
	}
	return tenantResponses, nil
}

func (s *TenantService) GetTenant(ctx context.Context, tenantID uuid.UUID) (*dto.TenantResponse, dto.ProblemError) {
	log := internal.GetLoggerFromContext(ctx)
	log.Debug("Retrieving tenant with: ", "tenant", tenantID)
	principal := internal.GetPrincipalFromContext(ctx)
	// Validate that the user has the required permissions to read the tenant.
	if err := principal.AssertCanDoAction(authz.EntityRead, authz.Entity{
		ID:       tenantID.String(),
		Type:     authz.TenantEntity,
		TenantID: tenantID,
	}, log); err != nil {
		return nil, dto.Error404NotFound("Tenant not found")
	}

	tenant, err := s.repo.GetTenant(ctx, tenantID)
	if err != nil {
		if errors.Is(err, repository.ErrNotExist) {
			return nil, dto.Error404NotFound("Tenant not found")
		}
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to retrieve tenant")
	}
	return &dto.TenantResponse{
		ID:              tenant.ID,
		Name:            tenant.Name,
		Logo:            tenant.Logo,
		SSOEmailDomains: tenant.SSOEmailDomains,
		CreatedOn:       tenant.CreatedOn,
		ExpiresOn:       tenant.ExpiresOn,
		ModifiedOn:      tenant.ModifiedOn,
		CreatedBy:       tenant.CreatedBy,
		ModifiedBy:      tenant.ModifiedBy,
		State:           tenant.State,
		AutoCreateUsers: tenant.AutoCreateUsers,
	}, nil
}

func (s *TenantService) CreateTenant(ctx context.Context, req *dto.CreateTenantRequest) (*dto.TenantResponse, dto.ProblemError) {
	log := internal.GetLoggerFromContext(ctx)
	log.Debug("Creating tenant with request", "tenant", req)
	principal := internal.GetPrincipalFromContext(ctx)

	// Validate that the user has the required permissions to create a tenant.
	if err := principal.AssertCanDoAction(authz.EntityCreate, authz.Entity{
		Type:     authz.TenantEntity,
		TenantID: principal.TenantID,
	}, log); err != nil {
		return nil, err
	}

	tenant := &model.Tenant{
		ID:              uuid.New(),
		Name:            req.Name,
		Logo:            req.Logo,
		SSOEmailDomains: req.SSOEmailDomains,
		ExpiresOn:       req.ExpiresOn,
		CreatedBy:       model.UserReference{ID: principal.UserID},
		ModifiedBy:      model.UserReference{ID: principal.UserID},
		State:           req.State,
		AutoCreateUsers: *req.AutoCreateUsers,
	}

	// Create the tenant and the system user in a transaction.
	err := s.repo.WithinTransaction(ctx, func(tranContext context.Context) error {
		err := s.repo.CreateTenant(tranContext, tenant)
		if err != nil {
			log.Error("Failed to create tenant", "error", err)
			return dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to create tenant", err)
		}

		// Create the default group for the tenant, in which all users will be added.
		group := &model.GroupCreateDTO{
			ID:        uuid.New(),
			TenantID:  tenant.ID,
			Name:      model.EveryoneGroupName,
			CreatedBy: principal.UserID,
		}
		err = s.repo.CreateGroup(tranContext, group)
		if err != nil {
			log.Error("Failed to create default group", "error", err)
			return dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to create default group", err)
		}

		// Allow any user within the tenant to read the tenant details
		err = s.repo.CreateAuthorizedAction(tranContext, &model.AuthorizedActionCreateDTO{
			ID:         uuid.New(),
			TenantID:   tenant.ID.String(),
			UserID:     nil,
			GroupID:    &group.ID,
			Action:     authz.EntityRead,
			EntityType: authz.TenantEntity.String(),
			EntityID:   tenant.ID.String(),
			CreatedBy:  principal.UserID,
			ExpiresOn:  nil,
		})
		if err != nil {
			log.Error("Failed to create default group authorized action", "error", err)
			return dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to create default group authorized action", err)
		}

		// Now grant the user that just created the tenant the required permissions to manage the tenant.
		authActions, err := s.repo.CreateAndGetAuthorizedActions(tranContext, &model.AuthorizedActionCreateDTO{
			ID:         uuid.New(),
			TenantID:   tenant.ID.String(),
			UserID:     &principal.UserID,
			GroupID:    nil,
			Action:     "*",
			EntityType: "*",
			EntityID:   "*",
			CreatedBy:  principal.UserID,
			ExpiresOn:  nil,
		})
		if err != nil {
			log.Error("Failed to create tenant authorized action", "error", err)
			return dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to create tenant authorized action", err)
		}
		// Refresh the principal authorized actions, as the user now has the required permissions to manage the tenant.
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

	// Note the use of the original context here, as the transaction context is no longer valid.
	return s.GetTenant(ctx, tenant.ID)
}

func (s *TenantService) UpdateTenant(ctx context.Context, tenantID uuid.UUID, req *dto.UpdateTenantRequest) (*dto.TenantResponse, dto.ProblemError) {
	log := internal.GetLoggerFromContext(ctx)
	log.Debug("Updating tenant with request", "tenant", req)
	principal := internal.GetPrincipalFromContext(ctx)

	// Retrieve the existing tenant
	tenant, err := s.repo.GetTenant(ctx, tenantID)
	if err != nil {
		if errors.Is(err, repository.ErrNotExist) {
			return nil, dto.Error404NotFound("Tenant not found")
		}
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to retrieve tenant")
	}

	// Validate that the user has the required permissions to update a tenant.
	if err := principal.AssertCanDoAction(authz.EntityUpdate, authz.Entity{
		ID:       tenant.ID.String(),
		Type:     authz.TenantEntity,
		TenantID: tenant.ID,
	}, log); err != nil {
		return nil, err
	}

	if err := mergeutil.ApplyPatch(tenant, req); err != nil {
		log.Error("Failed to apply tenant patch", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorParserType, "Failed to update tenant", err)
	}
	// Ensure that the tenant modified on field is updated.
	tenant.ModifiedOn = time.Now()
	tenant.ModifiedBy = model.UserReference{ID: principal.UserID}

	err = s.repo.UpdateTenant(ctx, tenant)
	if err != nil {
		log.Error("Failed to update tenant", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to update tenant", err)
	}

	return s.GetTenant(ctx, tenantID)
}

func (s *TenantService) DisableTenant(ctx context.Context, tenantID uuid.UUID) dto.ProblemError {
	log := internal.GetLoggerFromContext(ctx)
	log.Debug("Disabling tenant with request", "tenant", tenantID)
	principal := internal.GetPrincipalFromContext(ctx)

	// Validate that the user has the required permissions
	if err := principal.AssertCanDoAction(authz.TenantDisable, authz.Entity{
		ID:       tenantID.String(),
		Type:     authz.TenantEntity,
		TenantID: tenantID,
	}, log); err != nil {
		return err
	}

	tenant, err := s.repo.GetTenant(ctx, tenantID)
	if err != nil {
		if errors.Is(err, repository.ErrNotExist) {
			return dto.Error404NotFound("Tenant not found")
		}
		return dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to retrieve tenant")
	}

	if tenant.State == model.TenantStateInactive {
		return dto.Error400BadRequest(dto.ErrorValidationType, "Tenant is already disabled")
	}

	tenant.State = model.TenantStateInactive
	tenant.ModifiedBy = model.UserReference{ID: principal.UserID}

	err = s.repo.UpdateTenant(ctx, tenant)
	if err != nil {
		log.Error("Failed to disable tenant", "error", err)
		return dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to disable tenant", err)
	}
	return nil
}

func (s *TenantService) GetAllSSOConfigurations(ctx context.Context, tenantID uuid.UUID) ([]dto.TenantSSOConfigResponse, dto.ProblemError) {
	log := internal.GetLoggerFromContext(ctx)
	log.Debug("Retrieving all sso configurations for tenant", "tenant", tenantID)

	principal := internal.GetPrincipalFromContext(ctx)
	// Validate that the user has the required permissions to read the tenant sso config
	if err := principal.AssertCanDoAction(authz.EntityRead, authz.Entity{
		ID:       tenantID.String(),
		Type:     authz.TenantEntity,
		TenantID: tenantID,
	}, log); err != nil {
		return nil, err
	}

	configs, err := s.repo.GetAllSSOConfigurations(ctx, tenantID)
	if err != nil {
		log.Error("Failed to retrieve sso configurations", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to retrieve sso configurations")
	}

	configResponses := make([]dto.TenantSSOConfigResponse, 0, len(configs))
	for _, config := range configs {
		configData, err := config.GetConfig()
		if err != nil {
			log.Error("Failed to get config data", "error", err)
			return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to retrieve sso configurations")
		}
		configResponses = append(configResponses, dto.TenantSSOConfigResponse{
			TenantID:   config.TenantID,
			Name:       config.Name,
			Config:     configData.Sanitize(),
			Type:       config.Type,
			State:      config.State,
			CreatedOn:  config.CreatedOn,
			ModifiedOn: config.ModifiedOn,
			CreatedBy:  config.CreatedBy,
			ModifiedBy: config.ModifiedBy,
		})
	}
	return configResponses, nil
}

// GetSSOConfiguration retrieves a single SSO configuration by name for the tenant
func (s *TenantService) GetSSOConfiguration(ctx context.Context, tenantID uuid.UUID, name string) (*dto.TenantSSOConfigResponse, dto.ProblemError) {
	log := internal.GetLoggerFromContext(ctx)
	log.Debug("Retrieving sso configuration for tenant", "tenant", tenantID, "name", name)
	principal := internal.GetPrincipalFromContext(ctx)
	// Validate that the user has the required permissions to read the tenant sso config
	if err := principal.AssertCanDoAction(authz.EntityRead, authz.Entity{
		ID:       tenantID.String(),
		Type:     authz.TenantEntity,
		TenantID: tenantID,
	}, log); err != nil {
		return nil, err
	}

	config, err := s.repo.GetSSOConfiguration(ctx, tenantID, name)
	if err != nil {
		if errors.Is(err, repository.ErrNotExist) {
			return nil, dto.Error404NotFound("SSO configuration not found")
		}
		log.Error("Failed to retrieve sso configuration", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to retrieve sso configuration")
	}

	configData, err := config.GetConfig()
	if err != nil {
		log.Error("Failed to get config data", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to retrieve sso configuration")
	}

	return &dto.TenantSSOConfigResponse{
		TenantID:   config.TenantID,
		Name:       config.Name,
		Config:     configData.Sanitize(),
		Type:       config.Type,
		State:      config.State,
		CreatedOn:  config.CreatedOn,
		ModifiedOn: config.ModifiedOn,
		CreatedBy:  config.CreatedBy,
		ModifiedBy: config.ModifiedBy,
	}, nil
}

func (s *TenantService) CreateSSOConfiguration(ctx context.Context, tenantID uuid.UUID, req *dto.CreateTenantSSOConfig) (*dto.TenantSSOConfigResponse, dto.ProblemError) {
	log := internal.GetLoggerFromContext(ctx)
	log.Debug("Creating sso configuration with request", "config", req)
	principal := internal.GetPrincipalFromContext(ctx)

	// Validate that the user has the required permissions
	if err := principal.AssertCanDoAction(authz.TenantUpdateSSOConfig, authz.Entity{
		ID:       tenantID.String(),
		Type:     authz.TenantEntity,
		TenantID: tenantID,
	}, log); err != nil {
		return nil, err
	}

	// If the config is for a SAML configuration, and the user did not provide certificates, generate self-signed certificates.
	if req.Type == model.TenantSSOConfigTypeSAML {
		samlConfig, ok := req.Config.(*model.TenantSAMLConfig)
		if !ok {
			return nil, dto.Error400BadRequest(dto.ErrorValidationType, "Invalid SSO configuration type for SAML")
		}
		if strings.TrimSpace(samlConfig.SPCertificate) == "" || strings.TrimSpace(samlConfig.SPPrivateKey) == "" {
			log.Debug("Generating self-signed certificate for SAML configuration")
			keyPEM, certPEM, err := s.GenerateSamlCerts()
			if err != nil {
				log.Error("Failed to generate self-signed certificate", "error", err)
				return nil, dto.Error500InternalServerError(dto.ErrorValidationType, "Failed to generate self-signed certificate", err)
			}
			samlConfig.SPCertificate = string(certPEM)
			samlConfig.SPPrivateKey = string(keyPEM)
		}
	}

	err := req.Config.Encrypt(ctx, s.crypto)
	if err != nil {
		return nil, dto.Error500InternalServerError(dto.ErrorValidationType, "Failed to encrypt sso configuration", err)
	}

	configData, err := json.Marshal(req.Config)
	if err != nil {
		log.Error("Failed to marshal config data", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to create sso configuration", err)
	}

	config := &model.TenantSSOConfig{
		TenantID:  tenantID,
		Name:      req.Name,
		Config:    configData,
		Type:      req.Type,
		State:     req.State,
		CreatedBy: model.UserReference{ID: principal.UserID},
	}

	err = s.repo.CreateSSOConfiguration(ctx, config)
	if err != nil {
		log.Error("Failed to create sso configuration", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to create sso configuration", err)
	}

	// Fetch the persisted configuration from the DB and return it
	return s.GetSSOConfiguration(ctx, tenantID, config.Name)
}

func (s *TenantService) UpdateSSOConfiguration(ctx context.Context, tenantID uuid.UUID, name string, req *dto.UpdateTenantSSOConfig) (*dto.TenantSSOConfigResponse, dto.ProblemError) {
	log := internal.GetLoggerFromContext(ctx)
	log.Debug("Updating sso configuration with request", "config", req)
	principal := internal.GetPrincipalFromContext(ctx)

	// Validate that the user has the required permissions
	if err := principal.AssertCanDoAction(authz.TenantUpdateSSOConfig, authz.Entity{
		ID:       tenantID.String(),
		Type:     authz.TenantEntity,
		TenantID: tenantID,
	}, log); err != nil {
		return nil, err
	}

	// Retrieve the existing sso configuration
	config, err := s.repo.GetSSOConfiguration(ctx, tenantID, name)
	if err != nil {
		log.Error("Failed to retrieve sso configuration", "error", err)
		return nil, dto.Error404NotFound("Failed to retrieve sso configuration")
	}

	if err := mergeutil.ApplyPatch(config, struct {
		Name  *string                    `json:"name,omitempty"`
		Type  *model.TenantSSOConfigType `json:"type,omitempty"`
		State *model.SSOConfigState      `json:"state,omitempty"`
	}{
		Name:  req.Name,
		Type:  req.Type,
		State: req.State,
	}); err != nil {
		log.Error("Failed to patch SSO configuration metadata", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorParserType, "Failed to update sso configuration", err)
	}

	if req.Config != nil {
		// Get the current configuration based on its type
		currentConfig, err := config.GetConfig()
		if err != nil {
			return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to retrieve current SSO configuration", err)
		}

		// Unmarshal incoming JSON into the existing config
		err = mergeSSOConfig(currentConfig, *req.Config, s.crypto, ctx)
		if err != nil {
			return nil, dto.Error500InternalServerError(dto.ErrorValidationType, "Failed to merge sso configuration", err)
		}

		// Re-marshal the updated config back to JSON
		configData, err := json.Marshal(currentConfig)
		if err != nil {
			log.Error("Failed to marshal config data", "error", err)
			return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to update sso configuration", err)
		}
		config.Config = configData
	}

	// Ensure that the sso configuration modified on field is updated.
	config.ModifiedOn = time.Now()
	config.ModifiedBy = model.UserReference{ID: principal.UserID}

	err = s.repo.UpdateSSOConfiguration(ctx, config)
	if err != nil {
		log.Error("Failed to update sso configuration", "error", err)
		return nil, dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to update sso configuration", err)
	}

	// Fetch the persisted configuration from the DB and return it
	return s.GetSSOConfiguration(ctx, tenantID, config.Name)
}

func (s *TenantService) DeleteSSOConfiguration(ctx context.Context, tenantID uuid.UUID, name string) dto.ProblemError {
	log := internal.GetLoggerFromContext(ctx)
	log.Debug("Deleting sso configuration with request", "tenant", tenantID, "name", name)
	principal := internal.GetPrincipalFromContext(ctx)

	// Validate that the user has the required permissions
	if err := principal.AssertCanDoAction(authz.TenantUpdateSSOConfig, authz.Entity{
		ID:       tenantID.String(),
		Type:     authz.TenantEntity,
		TenantID: tenantID,
	}, log); err != nil {
		return err
	}

	err := s.repo.DeleteSSOConfiguration(ctx, tenantID, name)
	if err != nil {
		log.Error("Failed to delete sso configuration", "error", err)
		return dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to delete sso configuration", err)
	}
	return nil
}

func mergeSSOConfig(existing, newConfig model.TenantSSOConfigData, encryptor crypto.Encryptor, ctx context.Context) error {
	if reflect.TypeOf(existing) != reflect.TypeOf(newConfig) {
		return model.ErrInvalidConfigType
	}

	if err := mergeutil.Merge(existing, newConfig); err != nil {
		return err
	}

	switch cfg := newConfig.(type) {
	case *model.TenantOIDCConfig:
		if cfg.ClientSecret != "" {
			secret, err := encryptor.Encrypt(ctx, cfg.ClientSecret)
			if err != nil {
				return err
			}
			existing.(*model.TenantOIDCConfig).ClientSecret = secret
		}
	case *model.TenantSAMLConfig:
		if cfg.SPPrivateKey != "" {
			key, err := encryptor.Encrypt(ctx, cfg.SPPrivateKey)
			if err != nil {
				return err
			}
			existing.(*model.TenantSAMLConfig).SPPrivateKey = key
		}
	}

	return nil
}

// SendUsageDataReport generates and sends a usage data report for a tenant
func (s *TenantService) SendUsageDataReport(ctx context.Context, tenantID uuid.UUID, request *dto.UsageDataRequest) dto.ProblemError {
	log := internal.GetLoggerFromContext(ctx)
	principal := internal.GetPrincipalFromContext(ctx)

	// Validate that the user has the required permissions to access the tenant
	if err := principal.AssertCanDoAction(authz.EntityRead, authz.Entity{
		ID:       tenantID.String(),
		Type:     authz.TenantEntity,
		TenantID: tenantID,
	}, log); err != nil {
		return dto.Error404NotFound("Tenant not found")
	}

	// Validate that the user has the required permissions generate the usage report
	if err := principal.AssertCanDoAction(authz.TenantGenerateUsageReport, authz.Entity{
		ID:       tenantID.String(),
		Type:     authz.TenantEntity,
		TenantID: tenantID,
	}, log); err != nil {
		return dto.Error403Forbidden("Action not allowed")
	}

	// Set default date range if not provided
	from := request.From
	to := request.To
	if from.IsZero() {
		// default to 7 days ago
		from = time.Now().AddDate(0, 0, -7)
	}
	if to.IsZero() {
		to = time.Now()
	}

	// Get the tenant for email domain validation, we'll use this to make sure we're not sending client information to the wrong domain
	tenant, err := s.repo.GetTenant(ctx, tenantID)
	if err != nil {
		if errors.Is(err, repository.ErrNotExist) {
			return dto.Error404NotFound("Tenant not found")
		}
		log.Error("Error getting tenant", "error", err)
		return dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to retrieve tenant")
	}

	// validate that the email were sending is going to people that should be receiving it
	if err := s.validateEmails(request.ToEmails, tenant.SSOEmailDomains); err != nil {
		log.Error("Error validating to emails", "error", err)
		return dto.Error400BadRequest(dto.ErrorValidationType, err.Error())
	}

	if err := s.validateEmails(request.BCCEmails, tenant.SSOEmailDomains); err != nil {
		log.Error("Error validating BCC emails", "error", err)
		return dto.Error400BadRequest(dto.ErrorValidationType, err.Error())
	}

	// Get usage data from audit repository
	data, err := s.repo.GetTenantUsageData(ctx, tenantID, from, to)
	if err != nil {
		log.Error("Error getting tenant usage data", "error", err)
		return dto.Error500InternalServerError(dto.ErrorDatabaseType, "Failed to retrieve usage data")
	}

	log.Info("Tenant usage data retrieved", "count", len(data))

	// Generate Excel file
	xlsContent, fileName, err := s.generateUsageDataExcel(data, tenant.Name, from, to)
	if err != nil {
		log.Error("Error generating Excel file", "error", err)
		return dto.Error500InternalServerError(dto.ErrorUpstreamType, "Failed to generate report")
	}

	// Create email message
	emailBody := s.generateEmailBody(tenant.Name, from, to)
	emailMessage := &email.Message{
		To:       request.ToEmails,
		BCC:      request.BCCEmails,
		Subject:  "IQNECT Event Log",
		TextBody: emailBody,
		Attachments: []email.Attachment{
			{
				FileName: fileName,
				FileBody: base64.StdEncoding.EncodeToString(xlsContent),
			},
		},
	}

	// Send email
	if err := s.emailSender.SendEmail(ctx, emailMessage); err != nil {
		log.Error("Error sending email", "error", err)
		return dto.Error500InternalServerError(dto.ErrorUpstreamType, "Failed to send email", err)
	}

	log.Info("Usage data report sent successfully", "tenant_id", tenantID, "to_emails", request.ToEmails, "bcc_emails", request.BCCEmails)
	return nil
}

// validateEmails validates that email addresses are allowed for the tenant
func (s *TenantService) validateEmails(emails []string, validDomains []string) error {
	for i, mail := range emails {
		// trim any space
		mail = strings.TrimSpace(mail)
		emails[i] = mail

		// is this an IQNOX email?
		if strings.HasSuffix(mail, "@iqnox.com") {
			continue
		}

		for _, domain := range validDomains {
			if domain == "" {
				continue
			}

			// if the email does not have the same suffix as the tenant domain then we can't send the email
			if !strings.HasSuffix(mail, domain) {
				return fmt.Errorf("invalid email domain: %s, allowed domains: %v", mail, validDomains)
			}
		}
	}
	return nil
}

// generateUsageDataExcel creates an Excel file with the usage data
func (s *TenantService) generateUsageDataExcel(data []model.TenantUsageDataEvent, tenantName string, from, to time.Time) ([]byte, string, error) {
	const SheetUsageData = "Sheet1"

	f := excelize.NewFile()
	defer func() {
		if err := f.Close(); err != nil {
			// Log error but don't fail the operation
		}
	}()

	// Set header
	err := f.SetSheetRow(SheetUsageData, "A1", &[]interface{}{"ID", "Email", "Event", "Date"})
	if err != nil {
		return nil, "", err
	}

	// Create a timestamp format style with milliseconds
	dateStyle, err := f.NewStyle(&excelize.Style{
		NumFmt: 22, // should be m/d/yy h:mm
	})
	if err != nil {
		return nil, "", err
	}

	// Set data rows
	for idx, item := range data {
		cell, err := excelize.CoordinatesToCellName(1, idx+2)
		if err != nil {
			return nil, "", fmt.Errorf("error converting coordinates to cell name: %w", err)
		}
		err = f.SetSheetRow(SheetUsageData, cell, &[]interface{}{
			item.UserID.String(),
			item.Email,
			item.Event,
			item.Date,
		})
		if err != nil {
			return nil, "", err
		}
	}

	// Set date column style
	err = f.SetColStyle(SheetUsageData, "D", dateStyle)
	if err != nil {
		return nil, "", err
	}

	// Generate buffer
	xlsBuffer, err := f.WriteToBuffer()
	if err != nil {
		return nil, "", fmt.Errorf("error writing to buffer: %w", err)
	}

	fileName := fmt.Sprintf("iqnect_event_log_%s_%v_%v.xlsx", tenantName, from.Format("01-02-06"), to.Format("01-02-06"))
	return xlsBuffer.Bytes(), fileName, nil
}

// generateEmailBody creates the email body text
func (s *TenantService) generateEmailBody(tenantName string, from, to time.Time) string {
	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("This report contains the IQNECT event log for %s from %s to %s.\n\n", tenantName, from.Format(time.RFC822), to.Format(time.RFC822)))
	sb.WriteString("Please see the attached Excel report for more detailed information.\n\n")
	sb.WriteString("\n\nPlease note that this report is for internal use only and should not be shared outside of your organization. \nThis inbox does not receive replies. \nPlease reach out to your account manager or https://support.iqnect.ai/ with any questions, comments, or feedback. Thank you!\n\n")
	return sb.String()
}

// GenerateSamlCerts generates a 2048-bit PKCS#8 private key and a self-signed certificate in PEM format
// The certificate is valid for 2 years.
// Returns the private key PEM, certificate PEM, and error if any.
func (s *TenantService) GenerateSamlCerts() ([]byte, []byte, error) {
	// Generate RSA key
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, nil, err
	}

	// Create self-signed certificate template
	template := x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject: pkix.Name{
			Organization: []string{"IQNOX LLC"},
		},
		NotBefore:             time.Now(),
		NotAfter:              time.Now().Add(2 * 365 * 24 * time.Hour), // 2 year validity
		KeyUsage:              x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth, x509.ExtKeyUsageServerAuth},
		BasicConstraintsValid: true,
	}

	// Self-sign the certificate
	certDER, err := x509.CreateCertificate(rand.Reader, &template, &template, &privateKey.PublicKey, privateKey)
	if err != nil {
		return nil, nil, err
	}

	// Encode private key to PKCS#8 PEM
	key, err := x509.MarshalPKCS8PrivateKey(privateKey)
	if err != nil {
		return nil, nil, err
	}
	privateKeyPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "PRIVATE KEY",
		Bytes: key,
	})

	// Encode the certificate to PEM
	certPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "CERTIFICATE",
		Bytes: certDER,
	})

	return privateKeyPEM, certPEM, nil
}

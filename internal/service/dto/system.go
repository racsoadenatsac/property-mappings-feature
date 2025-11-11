package dto

import (
	"encoding/json"
	"time"

	"iqnect.ai/api/internal/model"

	"github.com/google/uuid"
)

type CreateSystemRequest struct {
	Name            string                  `json:"name" validate:"required"`
	AllowedOrigins  []string                `json:"allowed_origins" validate:"required"`
	Software        model.SupportedSystem   `json:"software" validate:"required,oneof=CODEBEAMER"`
	SoftwareVersion string                  `json:"software_version" validate:"required"`
	Config          model.SystemConfig      `json:"config" validate:"required"`
	Credentials     model.SystemCredentials `json:"credentials" validate:"required"`
}

type UpdateSystemRequest struct {
	Name            *string                `json:"name,omitempty" validate:"omitempty"`
	AllowedOrigins  *[]string              `json:"allowed_origins,omitempty" validate:"omitempty"`
	Software        *model.SupportedSystem `json:"software,omitempty" validate:"omitempty,oneof=CODEBEAMER"`
	SoftwareVersion *string                `json:"software_version,omitempty" validate:"omitempty"`
	// Note that `config` and `credentials are JSON raw messages,
	// as an update request may not contain the `Software` field, so we can't unmarshal it
	Config      json.RawMessage `json:"config,omitempty" validate:"omitempty"`
	Credentials json.RawMessage `json:"credentials,omitempty" validate:"omitempty"`
}

type SystemResponse struct {
	ID              uuid.UUID               `json:"id"`
	TenantID        uuid.UUID               `json:"tenant_id"`
	Name            string                  `json:"name"`
	AllowedOrigins  []string                `json:"allowed_origins"`
	Software        model.SupportedSystem   `json:"software"`
	SoftwareVersion string                  `json:"software_version"`
	Config          model.SystemConfig      `json:"config"`
	Credentials     model.SystemCredentials `json:"credentials"`
	CreatedOn       time.Time               `json:"created_on"`
	ModifiedOn      time.Time               `json:"modified_on,omitempty"`
	CreatedBy       model.UserReference     `json:"created_by"`
	ModifiedBy      model.UserReference     `json:"modified_by"`
	LastPolledOn    *time.Time              `json:"last_polled_on,omitempty"`
}

type SystemIntegrationCredentials struct {
	ClientID     string `json:"client_id"`
	ClientSecret string `json:"client_secret"`
}

func NewSystemResponse(system model.System) (*SystemResponse, ProblemError) {
	// return sanitized credentials
	systemCredentials, err := system.GetCredentials()
	if err != nil {
		return nil, Error500InternalServerError(ErrorDatabaseType, "Failed to get credentials", err)
	}
	// The allowed origins may be empty, so we need to check for nil
	if system.AllowedOrigins == nil {
		system.AllowedOrigins = make([]string, 0)
	}
	systemConfig, err := system.GetConfig()
	if err != nil {
		return nil, Error500InternalServerError(ErrorDatabaseType, "Failed to get config", err)
	}
	return &SystemResponse{
		ID:              system.ID,
		TenantID:        system.TenantID,
		Name:            system.Name,
		AllowedOrigins:  system.AllowedOrigins,
		Software:        system.Software,
		SoftwareVersion: system.SoftwareVersion,
		Config:          systemConfig,
		Credentials:     systemCredentials.Sanitize(),
		CreatedOn:       system.CreatedOn,
		ModifiedOn:      system.ModifiedOn,
		CreatedBy:       system.CreatedBy,
		ModifiedBy:      system.ModifiedBy,
		LastPolledOn:    system.LastPolledOn,
	}, nil
}

func (r *CreateSystemRequest) UnmarshalJSON(data []byte) error {
	type Alias CreateSystemRequest
	aux := &struct {
		*Alias
		Credentials json.RawMessage `json:"credentials"`
		Config      json.RawMessage `json:"config"`
	}{
		Alias: (*Alias)(r),
	}
	if err := json.Unmarshal(data, &aux); err != nil {
		return err
	}
	switch r.Software {
	case model.SupportedSystemCodebeamer:
		var credentials model.CodebeamerCredentials
		if err := json.Unmarshal(aux.Credentials, &credentials); err != nil {
			return err
		}
		r.Credentials = &credentials
		var config model.CodebeamerConfig
		if err := json.Unmarshal(aux.Config, &config); err != nil {
			return err
		}
		r.Config = &config
	}
	return nil
}

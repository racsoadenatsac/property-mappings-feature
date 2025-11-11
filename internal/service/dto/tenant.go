package dto

import (
	"encoding/json"
	"reflect"
	"time"

	"github.com/go-playground/validator/v10"
	"iqnect.ai/api/internal/model"

	"github.com/google/uuid"
)

type CreateTenantRequest struct {
	Name            string            `json:"name" validate:"not_blank"`
	Logo            []byte            `json:"logo,omitempty"`
	SSOEmailDomains []string          `json:"sso_email_domains" validate:"required"`
	ExpiresOn       time.Time         `json:"expires_on" validate:"required"`
	State           model.TenantState `json:"state" validate:"required,oneof=ACTIVE INACTIVE"`
	AutoCreateUsers *bool             `json:"auto_create_users" validate:"required"`
}

type UpdateTenantRequest struct {
	Name            *string            `json:"name,omitempty" validate:"omitempty"`
	Logo            *[]byte            `json:"logo,omitempty" validate:"omitempty"`
	SSOEmailDomains *[]string          `json:"sso_email_domains,omitempty" validate:"omitempty"`
	ExpiresOn       *time.Time         `json:"expires_on,omitempty" validate:"omitempty"`
	State           *model.TenantState `json:"state,omitempty" validate:"omitempty,oneof=ACTIVE INACTIVE"`
	AutoCreateUsers *bool              `json:"auto_create_users,omitempty" validate:"omitempty"`
}

type TenantResponse struct {
	ID              uuid.UUID           `json:"id"`
	Name            string              `json:"name"`
	Logo            []byte              `json:"logo,omitempty"`
	SSOEmailDomains []string            `json:"sso_email_domains"`
	CreatedOn       time.Time           `json:"created_on"`
	ExpiresOn       time.Time           `json:"expires_on"`
	ModifiedOn      time.Time           `json:"modified_on,omitempty"`
	CreatedBy       model.UserReference `json:"created_by"`
	ModifiedBy      model.UserReference `json:"modified_by"`
	State           model.TenantState   `json:"state"`
	AutoCreateUsers bool                `json:"auto_create_users"`
}

type CreateTenantSSOConfig struct {
	Name   string                    `json:"name" validate:"not_blank"`
	Config model.TenantSSOConfigData `json:"config" validate:"required"`
	Type   model.TenantSSOConfigType `json:"type" validate:"required,oneof=SAML OIDC"`
	State  model.SSOConfigState      `json:"state" validate:"required,oneof=ACTIVE INACTIVE"`
}

type UpdateTenantSSOConfig struct {
	Name   *string                    `json:"name,omitempty" validate:"omitempty"`
	Config *model.TenantSSOConfigData `json:"config,omitempty" validate:"-"`
	Type   *model.TenantSSOConfigType `json:"type,omitempty" validate:"omitempty,oneof=SAML OIDC"`
	State  *model.SSOConfigState      `json:"state,omitempty" validate:"omitempty,oneof=ACTIVE INACTIVE"`
}

type TenantSSOConfigResponse struct {
	TenantID   uuid.UUID                 `json:"tenant_id"`
	Name       string                    `json:"name"`
	Config     model.TenantSSOConfigData `json:"config"`
	Type       model.TenantSSOConfigType `json:"type"`
	State      model.SSOConfigState      `json:"state"`
	CreatedOn  time.Time                 `json:"created_on"`
	ModifiedOn time.Time                 `json:"modified_on,omitempty"`
	CreatedBy  model.UserReference       `json:"created_by"`
	ModifiedBy model.UserReference       `json:"modified_by"`
}

// UnmarshalJSON custom unmarshaling for CreateTenantSSOConfig.
func (c *CreateTenantSSOConfig) UnmarshalJSON(data []byte) error {
	type Alias CreateTenantSSOConfig
	aux := &struct {
		Config json.RawMessage `json:"config"`
		*Alias
	}{
		Alias: (*Alias)(c),
	}

	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}

	// Unmarshal Config field based on the Type field
	var config model.TenantSSOConfigData
	switch c.Type {
	case model.TenantSSOConfigTypeSAML:
		config = &model.TenantSAMLConfig{}
	case model.TenantSSOConfigTypeOIDC:
		config = &model.TenantOIDCConfig{}
	default:
		return model.ErrInvalidConfigType
	}

	if err := json.Unmarshal(aux.Config, config); err != nil {
		return model.ErrUnmarshalSSOConfig
	}

	c.Config = config
	return nil
}

// UnmarshalJSON custom unmarshaling for UpdateTenantSSOConfig.
func (u *UpdateTenantSSOConfig) UnmarshalJSON(data []byte) error {
	type Alias UpdateTenantSSOConfig
	aux := &struct {
		Config json.RawMessage `json:"config"`
		*Alias
	}{
		Alias: (*Alias)(u),
	}

	if err := json.Unmarshal(data, aux); err != nil {
		return err
	}

	// Unmarshal Config field based on the Type field
	var config model.TenantSSOConfigData
	switch *u.Type {
	case model.TenantSSOConfigTypeSAML:
		config = &model.TenantSAMLConfig{}
	case model.TenantSSOConfigTypeOIDC:
		config = &model.TenantOIDCConfig{}
	default:
		return model.ErrInvalidConfigType
	}

	if aux.Config != nil {
		if err := json.Unmarshal(aux.Config, config); err != nil {
			return model.ErrUnmarshalSSOConfig
		}
		u.Config = &config
	}
	return nil
}

// CustomUpdateTenantSSOConfigValidator performs struct-level validation on UpdateTenantSSOConfig.
// It validates only non-zero fields within the Config struct, effectively making them optional.
func CustomUpdateTenantSSOConfigValidator(sl validator.StructLevel) {
	// Retrieve the UpdateTenantSSOConfig instance
	config := sl.Current().Interface().(UpdateTenantSSOConfig)

	// If Config is nil, skip further validation
	if config.Config == nil {
		return
	}

	// Check if Config has an OIDC or SAML config and validate non-zero fields only
	v := sl.Validator() // Access to the validator instance

	val := reflect.ValueOf(*config.Config).Elem()
	typ := val.Type()
	// Iterate over fields, validating only those with non-zero values
	for i := 0; i < val.NumField(); i++ {
		field := val.Field(i)
		fieldName := typ.Field(i).Name

		// Validate only non-zero fields
		if !field.IsZero() {
			err := v.Var(field.Interface(), typ.Field(i).Tag.Get("validate"))
			if err != nil {
				// Report error to StructLevel for proper error handling
				sl.ReportError(field.Interface(), fieldName, fieldName, err.Error(), "")
			}
		}
	}

}

// UsageDataRequest represents a request to send usage data report
type UsageDataRequest struct {
	From      time.Time `json:"from" validate:""`
	To        time.Time `json:"to" validate:""`
	ToEmails  []string  `json:"to_emails" validate:"required,min=1,dive,email"`
	BCCEmails []string  `json:"bcc_emails" validate:"omitempty,dive,email"`
}

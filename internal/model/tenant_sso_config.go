package model

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"golang.org/x/oauth2"
	"iqnect.ai/api/internal/crypto"

	"github.com/google/uuid"
)

// SSONamedUser stores the SSOID and Email
// I know, you're asking why we need both.. well
// the way this is checked is usually by a system plugin (like cb) sending over the
// user id of the person logged in. This user id is most likely either an SSOID or an Email
// sometimes these will be the same thing.. it depends on how it was mapped. This seemed like
// the best way to capture this information and so we can check against both.
type SSONamedUser struct {
	SSOID     string    `json:"id"`         // The sso id of the user
	Email     string    `json:"email"`      // the email of the user
	ExpiresOn time.Time `json:"expiration"` // When this user should expire
}

// TenantSSOConfigData is the interface for tenant configuration types.
type TenantSSOConfigData interface {
	Encrypt(ctx context.Context, encryptor crypto.Encryptor) error
	Decrypt(ctx context.Context, encryptor crypto.Encryptor) error
	// Sanitize removes sensitive information from the struct.
	Sanitize() TenantSSOConfigData
}

// TenantClaimsMapping stores the mapping of claims from the SSO provider to the user's data.
type TenantClaimsMapping struct {
	Email       string `json:"email" validate:"required"`        // Name of the claim that will be mapped to the user's email
	DisplayName string `json:"display_name" validate:"required"` // Name of the claim that will be mapped to the user's display name
	SSOID       string `json:"sso_id" validate:"required"`       // Name of the claim that will be mapped to the user's sso id
}

// TenantOIDCConfig stores the OpenID Connect (OIDC) configuration for tenants.
type TenantOIDCConfig struct {
	ClientID     string              `json:"client_id" validate:"required"`
	ClientSecret string              `json:"client_secret" validate:"required"`
	AuthURL      string              `json:"auth_url" validate:"required,url"`
	TokenURL     string              `json:"token_url" validate:"required,url"`
	UserInfoURL  string              `json:"user_info_url" validate:"required,url"`
	Scopes       []string            `json:"scopes"`
	Claims       TenantClaimsMapping `json:"claims" validate:"required"`
	UsePKCE      bool                `json:"use_pkce,omitempty" validate:"omitempty"`
	AuthStyle    oauth2.AuthStyle    `json:"auth_style"`
}

// Encrypt encrypts the client secret field of the TenantOIDCConfig struct.
func (t *TenantOIDCConfig) Encrypt(ctx context.Context, encryptor crypto.Encryptor) error {
	// encrypt only the client secret field
	encryptedClientSecret, err := encryptor.Encrypt(ctx, t.ClientSecret)
	if err != nil {
		return err
	}

	t.ClientSecret = encryptedClientSecret
	return nil
}

// Decrypt decrypts the client secret field of the TenantOIDCConfig struct.
func (t *TenantOIDCConfig) Decrypt(ctx context.Context, encryptor crypto.Encryptor) error {
	// decrypt only the client secret field
	decryptedClientSecret, err := encryptor.Decrypt(ctx, t.ClientSecret)
	if err != nil {
		return err
	}

	t.ClientSecret = decryptedClientSecret
	return nil
}

// Sanitize removes sensitive information from the struct.
func (t *TenantOIDCConfig) Sanitize() TenantSSOConfigData {
	// Create a copy of the struct
	sanitizedConfig := *t

	// Replace ClientSecret with "***"
	sanitizedConfig.ClientSecret = "***"
	return &sanitizedConfig
}

// TenantSAMLConfig stores the Security Assertion Markup Language (SAML) configuration for tenants.
type TenantSAMLConfig struct {
	EntityID           string              `json:"entity_id,omitempty" validate:"omitempty,url"`
	IDPMetadataURL     string              `json:"idp_metadata_url" validate:"required,url"`
	IDPMetadata        *string             `json:"idp_metadata" validate:"omitempty"`
	IDPMetadataExpires *time.Time          `json:"idp_metadata_expires"`
	SPCertificate      string              `json:"sp_certificate" validate:""`
	SPPrivateKey       string              `json:"sp_private_key" validate:""`
	RedirectBinding    string              `json:"redirect_binding" validate:"required"`
	Claims             TenantClaimsMapping `json:"claims" validate:"required"`
}

// Encrypt encrypts the SPPrivateKey field of the TenantSAMLConfig struct.
func (t *TenantSAMLConfig) Encrypt(ctx context.Context, encryptor crypto.Encryptor) error {
	// encrypt only the SPPrivateKey field
	encryptedSPPrivateKey, err := encryptor.Encrypt(ctx, t.SPPrivateKey)
	if err != nil {
		return err
	}

	t.SPPrivateKey = encryptedSPPrivateKey
	return nil
}

// Decrypt decrypts the SPPrivateKey field of the TenantSAMLConfig struct.
func (t *TenantSAMLConfig) Decrypt(ctx context.Context, encryptor crypto.Encryptor) error {
	// decrypt only the SPPrivateKey field
	decryptedSPPrivateKey, err := encryptor.Decrypt(ctx, t.SPPrivateKey)
	if err != nil {
		return err
	}

	t.SPPrivateKey = decryptedSPPrivateKey
	return nil
}

// Sanitize removes sensitive information from the struct.
func (t *TenantSAMLConfig) Sanitize() TenantSSOConfigData {
	// Create a copy of the struct
	sanitizedConfig := *t

	// Replace SPPrivateKey with "***"
	sanitizedConfig.SPPrivateKey = "***"
	return &sanitizedConfig
}

// TenantSSOConfig stores the SSO configuration for tenants, specific to the type of the configuration.
// At any time, a tenant can have only one SSO configuration with the active state.
type TenantSSOConfig struct {
	TenantID   uuid.UUID           `db:"tenant_id" json:"tenant_id"`     // Identifier of the tenant
	Name       string              `db:"name" json:"name"`               // Name of the SSO configuration
	Config     json.RawMessage     `db:"config" json:"config"`           // Configuration for the SSO provider, specific to the type of the config.
	Type       TenantSSOConfigType `db:"type" json:"type"`               // Type of the SSO configuration
	State      SSOConfigState      `db:"state" json:"state"`             // State of the SSO configuration
	CreatedOn  time.Time           `db:"created_on" json:"created_on"`   // Timestamp when the SSO configuration was created
	ModifiedOn time.Time           `db:"modified_on" json:"modified_on"` // Timestamp when the SSO configuration was last modified
	CreatedBy  UserReference       `db:"created_by" json:"created_by"`   // Data about the user who created this record
	ModifiedBy UserReference       `db:"modified_by" json:"modified_by"` // Data about the user who last modified this record
}

// TenantSSOConfigType represents the type of the SSO configuration.
type TenantSSOConfigType string

const (
	TenantSSOConfigTypeSAML TenantSSOConfigType = "SAML" // SAML-based SSO configuration
	TenantSSOConfigTypeOIDC TenantSSOConfigType = "OIDC" // OpenID Connect (OIDC)-based SSO configuration
)

// SSOConfigState represents the state of the SSO configuration.
type SSOConfigState string

const (
	SSOConfigStateActive   SSOConfigState = "ACTIVE"   // The SSO configuration is active and can be used for authentication
	SSOConfigStateInactive SSOConfigState = "INACTIVE" // The SSO configuration is inactive and cannot be used for authentication
)

// Define errors for SSO configuration that can appear while marshaling and unmarshaling.
var (
	ErrInvalidConfigType  = errors.New("invalid SSO config type")
	ErrUnmarshalSSOConfig = errors.New("failed to unmarshal SSO config")
	ErrMarshalSSOConfig   = errors.New("failed to marshal SSO config")
)

// GetConfig Returns the appropriate struct based on the SSO configuration type.
func (tsc *TenantSSOConfig) GetConfig() (TenantSSOConfigData, error) {
	switch tsc.Type {
	case TenantSSOConfigTypeSAML:
		var config TenantSAMLConfig
		if err := json.Unmarshal(tsc.Config, &config); err != nil {
			return nil, ErrUnmarshalSSOConfig
		}
		return &config, nil
	case TenantSSOConfigTypeOIDC:
		var config TenantOIDCConfig
		if err := json.Unmarshal(tsc.Config, &config); err != nil {
			return nil, ErrUnmarshalSSOConfig
		}
		return &config, nil
	default:
		return nil, ErrInvalidConfigType
	}
}

func (tsc *TenantSSOConfig) GetSAMLConfig() (*TenantSAMLConfig, error) {
	if tsc.Type != TenantSSOConfigTypeSAML {
		return nil, ErrInvalidConfigType
	}
	var config TenantSAMLConfig
	if err := json.Unmarshal(tsc.Config, &config); err != nil {
		return nil, ErrUnmarshalSSOConfig
	}
	return &config, nil
}

func (tsc *TenantSSOConfig) GetOIDCConfig() (*TenantOIDCConfig, error) {
	if tsc.Type != TenantSSOConfigTypeOIDC {
		return nil, ErrInvalidConfigType
	}
	var config TenantOIDCConfig
	if err := json.Unmarshal(tsc.Config, &config); err != nil {
		return nil, ErrUnmarshalSSOConfig
	}
	return &config, nil
}

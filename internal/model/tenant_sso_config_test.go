package model

import (
	"encoding/json"
	"testing"
	"time"

	"iqnect.ai/api/internal/constants"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func TestGetConfigSAML(t *testing.T) {
	idpMetadata := "metadata"
	idpMetadataExpires := time.Now().Add(24 * time.Hour)
	config := TenantSAMLConfig{
		EntityID:           "https://app.iqnect.ai",
		IDPMetadataURL:     "https://idp.example.com/metadata",
		IDPMetadata:        &idpMetadata,
		IDPMetadataExpires: &idpMetadataExpires,
		SPCertificate:      "certificate",
		SPPrivateKey:       "private_key",
		RedirectBinding:    "redirect_binding",
	}
	configData, _ := json.Marshal(config)

	tenantConfig := TenantSSOConfig{
		TenantID:  uuid.New(),
		Config:    configData,
		Type:      TenantSSOConfigTypeSAML,
		State:     SSOConfigStateActive,
		CreatedOn: time.Now(),
		CreatedBy: UserReference{ID: constants.SystemUserID},
	}

	result, err := tenantConfig.GetConfig()
	assert.NoError(t, err)
	assert.NotNil(t, result)

	samlConfig, ok := result.(*TenantSAMLConfig)
	assert.True(t, ok, "Expected result to be *TenantSAMLConfig")
	assert.Equal(t, config.IDPMetadataURL, samlConfig.IDPMetadataURL)
	assert.Equal(t, config.EntityID, samlConfig.EntityID)
}

func TestGetConfigOIDC(t *testing.T) {
	config := TenantOIDCConfig{
		ClientSecret: "secret",
		AuthURL:      "https://auth.example.com",
		TokenURL:     "https://token.example.com",
		UserInfoURL:  "https://userinfo.example.com",
		Scopes:       []string{"openid", "profile"},
		UsePKCE:      true,
	}
	configData, _ := json.Marshal(config)

	tenantConfig := TenantSSOConfig{
		TenantID:  uuid.New(),
		Config:    configData,
		Type:      TenantSSOConfigTypeOIDC,
		State:     SSOConfigStateActive,
		CreatedOn: time.Now(),
		CreatedBy: UserReference{ID: constants.SystemUserID},
	}

	result, err := tenantConfig.GetConfig()
	assert.NoError(t, err)
	assert.NotNil(t, result)

	oidcConfig, ok := result.(*TenantOIDCConfig)
	assert.True(t, ok, "Expected result to be *TenantOIDCConfig")
	assert.Equal(t, config.ClientSecret, oidcConfig.ClientSecret)
}

func TestGetConfigInvalidType(t *testing.T) {
	tenantConfig := TenantSSOConfig{
		TenantID:  uuid.New(),
		Config:    json.RawMessage(`{}`),
		Type:      "INVALID",
		State:     SSOConfigStateActive,
		CreatedOn: time.Now(),
		CreatedBy: UserReference{ID: constants.SystemUserID},
	}

	_, err := tenantConfig.GetConfig()
	assert.ErrorIs(t, err, ErrInvalidConfigType)
}

func TestGetConfigUnmarshalError(t *testing.T) {
	tenantConfig := TenantSSOConfig{
		TenantID:  uuid.New(),
		Config:    json.RawMessage(`invalid json`),
		Type:      TenantSSOConfigTypeSAML,
		State:     SSOConfigStateActive,
		CreatedOn: time.Now(),
		CreatedBy: UserReference{ID: constants.SystemUserID},
	}

	_, err := tenantConfig.GetConfig()
	assert.ErrorIs(t, err, ErrUnmarshalSSOConfig)
}

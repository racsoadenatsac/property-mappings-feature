package service

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"iqnect.ai/api/internal"
	"iqnect.ai/api/internal/crypto"
	"iqnect.ai/api/internal/model"
	"iqnect.ai/api/internal/repository"
	"iqnect.ai/api/internal/service/dto"
)

func TestSSOLogin_IQNECTFrontendMultipleTenants(t *testing.T) {
	tenantOne := model.Tenant{ID: uuid.New(), Name: "Tenant One"}
	tenantTwo := model.Tenant{ID: uuid.New(), Name: "Tenant Two"}

	repo := &stubSSORepository{
		system: &model.System{
			ID:             uuid.New(),
			TenantID:       uuid.New(),
			AllowedOrigins: []string{"http://localhost:80"},
			Software:       model.SupportedSystemIQNECTFrontend,
		},
		tenantsByDomain: map[string][]model.Tenant{
			"example.com": {tenantOne, tenantTwo},
		},
	}

	svc := newTestSSOService(t, repo)

	ctx := testContext()
	resp, serr := svc.SSOLogin(ctx, &dto.SSOLoginRequest{
		Origin:       "http://localhost:80",
		RedirectURL:  "http://localhost:80/callback",
		EmailAddress: "user@example.com",
		RequestID:    uuid.NewString(),
	})

	require.NoError(t, serr)
	require.NotNil(t, resp)
	require.Len(t, resp.Tenants, 2)
	require.Empty(t, resp.RedirectURL)
	require.Empty(t, resp.TemporaryJWT)
}

func TestSSOLogin_IQNECTFrontendSelectedTenant(t *testing.T) {
	tenantID := uuid.New()

	oidcConfig := &model.TenantOIDCConfig{
		ClientID:     "client-id",
		ClientSecret: "secret",
		AuthURL:      "https://idp.example.com/auth",
		TokenURL:     "https://idp.example.com/token",
		UserInfoURL:  "https://idp.example.com/userinfo",
		Scopes:       []string{"openid"},
		Claims: model.TenantClaimsMapping{
			Email:       "email",
			DisplayName: "name",
			SSOID:       "sub",
		},
	}

	cfgBytes, err := json.Marshal(oidcConfig)
	require.NoError(t, err)

	repo := &stubSSORepository{
		system: &model.System{
			ID:             uuid.New(),
			TenantID:       uuid.New(),
			AllowedOrigins: []string{"http://localhost:80"},
			Software:       model.SupportedSystemIQNECTFrontend,
		},
		tenantsByDomain: map[string][]model.Tenant{
			"example.com": {{ID: tenantID, Name: "Tenant Match"}},
		},
		activeConfigs: map[uuid.UUID]*model.TenantSSOConfig{
			tenantID: {
				TenantID: tenantID,
				Name:     "default",
				Config:   cfgBytes,
				Type:     model.TenantSSOConfigTypeOIDC,
				State:    model.SSOConfigStateActive,
			},
		},
	}

	svc := newTestSSOService(t, repo)

	ctx := testContext()
	resp, serr := svc.SSOLogin(ctx, &dto.SSOLoginRequest{
		Origin:       "http://localhost:80",
		RedirectURL:  "http://localhost:80/callback",
		EmailAddress: "user@example.com",
		TenantID:     &tenantID,
		RequestID:    uuid.NewString(),
	})

	require.NoError(t, serr)
	require.NotNil(t, resp)
	require.NotEmpty(t, resp.RedirectURL)
	require.NotEmpty(t, resp.TemporaryJWT)
	require.Nil(t, resp.Tenants)

	require.NotNil(t, repo.lastRedirectState)
	require.Equal(t, tenantID, repo.lastRedirectState.TenantID)
	require.Len(t, repo.createdVendable, 1)
	require.Equal(t, repo.createdVendable[0].ID, repo.lastRedirectState.TemporaryJWTID)
}

func TestSSOLogin_InvalidOrigin(t *testing.T) {
	svc := newTestSSOService(t, &stubSSORepository{})

	ctx := testContext()
	resp, serr := svc.SSOLogin(ctx, &dto.SSOLoginRequest{
		Origin:      "::://bad-origin",
		RedirectURL: "http://localhost:80/callback",
		RequestID:   uuid.NewString(),
	})

	require.Nil(t, resp)
	require.NotNil(t, serr)
	require.Equal(t, http.StatusBadRequest, serr.GetStatus())
}

func TestSSOLogin_SystemLookupError(t *testing.T) {
	repo := &stubSSORepository{getSystemErr: errors.New("boom")}
	svc := newTestSSOService(t, repo)

	ctx := testContext()
	resp, serr := svc.SSOLogin(ctx, &dto.SSOLoginRequest{
		Origin:      "http://localhost:80",
		RedirectURL: "http://localhost:80/callback",
		RequestID:   uuid.NewString(),
	})

	require.Nil(t, resp)
	require.NotNil(t, serr)
	require.Equal(t, http.StatusInternalServerError, serr.GetStatus())
}

func TestSSOLogin_DisallowedRedirect(t *testing.T) {
	repo := &stubSSORepository{
		system: &model.System{
			ID:             uuid.New(),
			TenantID:       uuid.New(),
			AllowedOrigins: []string{"http://localhost:80"},
			Software:       model.SupportedSystemCodebeamer,
		},
	}
	svc := newTestSSOService(t, repo)

	ctx := testContext()
	resp, serr := svc.SSOLogin(ctx, &dto.SSOLoginRequest{
		Origin:      "http://localhost:80",
		RedirectURL: "http://malicious.example.com/callback",
		RequestID:   uuid.NewString(),
	})

	require.Nil(t, resp)
	require.NotNil(t, serr)
	require.Equal(t, http.StatusBadRequest, serr.GetStatus())
}

func TestSSOLogin_IQNECTFrontendNoTenantMatch(t *testing.T) {
	repo := &stubSSORepository{
		system: &model.System{
			ID:             uuid.New(),
			TenantID:       uuid.New(),
			AllowedOrigins: []string{"http://localhost:80"},
			Software:       model.SupportedSystemIQNECTFrontend,
		},
		tenantsByDomain: map[string][]model.Tenant{},
	}

	svc := newTestSSOService(t, repo)

	ctx := testContext()
	resp, serr := svc.SSOLogin(ctx, &dto.SSOLoginRequest{
		Origin:       "http://localhost:80",
		RedirectURL:  "http://localhost:80/callback",
		EmailAddress: "user@example.com",
		RequestID:    uuid.NewString(),
	})

	require.Nil(t, resp)
	require.NotNil(t, serr)
	require.Equal(t, http.StatusNotFound, serr.GetStatus())
}

func TestSSOLogin_IQNECTFrontendTenantMismatch(t *testing.T) {
	tenantID := uuid.New()
	repo := &stubSSORepository{
		system: &model.System{
			ID:             uuid.New(),
			TenantID:       uuid.New(),
			AllowedOrigins: []string{"http://localhost:80"},
			Software:       model.SupportedSystemIQNECTFrontend,
		},
		tenantsByDomain: map[string][]model.Tenant{
			"example.com": {{ID: tenantID, Name: "Tenant A"}},
		},
	}

	svc := newTestSSOService(t, repo)

	otherID := uuid.New()
	ctx := testContext()
	resp, serr := svc.SSOLogin(ctx, &dto.SSOLoginRequest{
		Origin:       "http://localhost:80",
		RedirectURL:  "http://localhost:80/callback",
		EmailAddress: "user@example.com",
		TenantID:     &otherID,
		RequestID:    uuid.NewString(),
	})

	require.Nil(t, resp)
	require.NotNil(t, serr)
	require.Equal(t, http.StatusNotFound, serr.GetStatus())
}

func TestSSOLogin_GetActiveConfigError(t *testing.T) {
	repo := &stubSSORepository{
		system: &model.System{
			ID:             uuid.New(),
			TenantID:       uuid.New(),
			AllowedOrigins: []string{"http://localhost:80"},
			Software:       model.SupportedSystemCodebeamer,
		},
		getActiveConfigErr: errors.New("no config"),
	}

	svc := newTestSSOService(t, repo)

	ctx := testContext()
	resp, serr := svc.SSOLogin(ctx, &dto.SSOLoginRequest{
		Origin:      "http://localhost:80",
		RedirectURL: "http://localhost:80/callback",
		RequestID:   uuid.NewString(),
	})

	require.Nil(t, resp)
	require.NotNil(t, serr)
	require.Equal(t, http.StatusInternalServerError, serr.GetStatus())
}

func TestSSOLogin_DecryptError(t *testing.T) {
	tenantID := uuid.New()
	repo := &stubSSORepository{
		system: &model.System{
			ID:             uuid.New(),
			TenantID:       tenantID,
			AllowedOrigins: []string{"http://localhost:80"},
			Software:       model.SupportedSystemCodebeamer,
		},
		activeConfigs: map[uuid.UUID]*model.TenantSSOConfig{
			tenantID: {
				TenantID: tenantID,
				Name:     "default",
				Config:   mustMarshal(t, &model.TenantOIDCConfig{}),
				Type:     model.TenantSSOConfigTypeOIDC,
				State:    model.SSOConfigStateActive,
			},
		},
	}

	svc := newTestSSOServiceWithEncryptor(t, repo, failingDecryptEncryptor{})

	ctx := testContext()
	resp, serr := svc.SSOLogin(ctx, &dto.SSOLoginRequest{
		Origin:      "http://localhost:80",
		RedirectURL: "http://localhost:80/callback",
		RequestID:   uuid.NewString(),
	})

	require.Nil(t, resp)
	require.NotNil(t, serr)
	require.Equal(t, http.StatusInternalServerError, serr.GetStatus())
}

func TestSSOLogin_CreateVendableJWTError(t *testing.T) {
	tenantID := uuid.New()
	repo := &stubSSORepository{
		system: &model.System{
			ID:             uuid.New(),
			TenantID:       tenantID,
			AllowedOrigins: []string{"http://localhost:80"},
			Software:       model.SupportedSystemCodebeamer,
		},
		activeConfigs: map[uuid.UUID]*model.TenantSSOConfig{
			tenantID: {
				TenantID: tenantID,
				Name:     "default",
				Config:   mustMarshal(t, &model.TenantOIDCConfig{}),
				Type:     model.TenantSSOConfigTypeOIDC,
				State:    model.SSOConfigStateActive,
			},
		},
		createVendableErr: errors.New("db down"),
	}

	svc := newTestSSOService(t, repo)

	ctx := testContext()
	resp, serr := svc.SSOLogin(ctx, &dto.SSOLoginRequest{
		Origin:      "http://localhost:80",
		RedirectURL: "http://localhost:80/callback",
		RequestID:   uuid.NewString(),
	})

	require.Nil(t, resp)
	require.NotNil(t, serr)
	require.Equal(t, http.StatusInternalServerError, serr.GetStatus())
}

func TestSSOLogin_CreateRedirectStateError(t *testing.T) {
	tenantID := uuid.New()
	repo := &stubSSORepository{
		system: &model.System{
			ID:             uuid.New(),
			TenantID:       tenantID,
			AllowedOrigins: []string{"http://localhost:80"},
			Software:       model.SupportedSystemCodebeamer,
		},
		activeConfigs: map[uuid.UUID]*model.TenantSSOConfig{
			tenantID: {
				TenantID: tenantID,
				Name:     "default",
				Config:   mustMarshal(t, &model.TenantOIDCConfig{}),
				Type:     model.TenantSSOConfigTypeOIDC,
				State:    model.SSOConfigStateActive,
			},
		},
		createRedirectStateErr: errors.New("db down"),
	}

	svc := newTestSSOService(t, repo)

	ctx := testContext()
	resp, serr := svc.SSOLogin(ctx, &dto.SSOLoginRequest{
		Origin:      "http://localhost:80",
		RedirectURL: "http://localhost:80/callback",
		RequestID:   uuid.NewString(),
	})

	require.Nil(t, resp)
	require.NotNil(t, serr)
	require.Equal(t, http.StatusInternalServerError, serr.GetStatus())
}

func newTestSSOService(t *testing.T, repo repository.EntitiesRepository) *SSOService {
	return newTestSSOServiceWithEncryptor(t, repo, stubEncryptor{})
}

func newTestSSOServiceWithEncryptor(t *testing.T, repo repository.EntitiesRepository, encryptor crypto.Encryptor) *SSOService {
	t.Helper()

	root, err := url.Parse("https://api.example.com")
	require.NoError(t, err)

	jwtService := crypto.NewLocalJWTService([]byte("super-secret"))

	return NewSSOService(root, &http.Client{Timeout: time.Second}, encryptor, jwtService, repo)
}

func testContext() context.Context {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	ctx := context.Background()
	ctx = context.WithValue(ctx, internal.ContextKeyLogger, logger)
	ctx = context.WithValue(ctx, internal.ContextKeyRequestID, "test-request")
	return ctx
}

type stubEncryptor struct{}

func (stubEncryptor) Encrypt(ctx context.Context, v string) (string, error) { return v, nil }
func (stubEncryptor) EncryptBytes(ctx context.Context, b []byte) (string, error) {
	return string(b), nil
}
func (stubEncryptor) Decrypt(ctx context.Context, v string) (string, error) { return v, nil }
func (stubEncryptor) DecryptToBytes(ctx context.Context, v string) ([]byte, error) {
	return []byte(v), nil
}

type failingDecryptEncryptor struct{}

func (failingDecryptEncryptor) Encrypt(ctx context.Context, v string) (string, error) { return v, nil }
func (failingDecryptEncryptor) EncryptBytes(ctx context.Context, b []byte) (string, error) {
	return string(b), nil
}
func (failingDecryptEncryptor) Decrypt(ctx context.Context, v string) (string, error) {
	return "", errors.New("decrypt failure")
}
func (failingDecryptEncryptor) DecryptToBytes(ctx context.Context, v string) ([]byte, error) {
	return nil, errors.New("decrypt failure")
}

type stubSSORepository struct {
	repository.EntitiesRepository

	system                 *model.System
	tenantsByDomain        map[string][]model.Tenant
	activeConfigs          map[uuid.UUID]*model.TenantSSOConfig
	lastRedirectState      *model.RedirectState
	createdVendable        []*model.VendableJWT
	getSystemErr           error
	getActiveConfigErr     error
	createVendableErr      error
	createRedirectStateErr error
}

func (s *stubSSORepository) GetSystemForOrigin(ctx context.Context, origin string) (*model.System, error) {
	if s.getSystemErr != nil {
		return nil, s.getSystemErr
	}
	if s.system == nil {
		sys := &model.System{
			ID:             uuid.New(),
			TenantID:       uuid.New(),
			AllowedOrigins: []string{origin},
			Software:       model.SupportedSystemCodebeamer,
		}
		return sys, nil
	}
	return s.system, nil
}

func (s *stubSSORepository) GetTenantsForSSOEmailDomain(ctx context.Context, domain string) ([]model.Tenant, error) {
	if s.tenantsByDomain == nil {
		return []model.Tenant{}, nil
	}
	if tenants, ok := s.tenantsByDomain[domain]; ok {
		return tenants, nil
	}
	return []model.Tenant{}, nil
}

func (s *stubSSORepository) GetActiveSSOConfiguration(ctx context.Context, id uuid.UUID) (*model.TenantSSOConfig, error) {
	if s.getActiveConfigErr != nil {
		return nil, s.getActiveConfigErr
	}
	if s.activeConfigs == nil {
		return nil, repository.ErrNotExist
	}
	if cfg, ok := s.activeConfigs[id]; ok {
		return cfg, nil
	}
	return nil, repository.ErrNotExist
}

func (s *stubSSORepository) CreateVendableJWT(ctx context.Context, jwt *model.VendableJWT) error {
	if s.createVendableErr != nil {
		return s.createVendableErr
	}
	s.createdVendable = append(s.createdVendable, jwt)
	return nil
}

func (s *stubSSORepository) CreateRedirectState(ctx context.Context, state *model.RedirectState) error {
	if s.createRedirectStateErr != nil {
		return s.createRedirectStateErr
	}
	copied := *state
	s.lastRedirectState = &copied
	return nil
}

func mustMarshal(t *testing.T, v any) []byte {
	t.Helper()
	data, err := json.Marshal(v)
	require.NoError(t, err)
	return data
}

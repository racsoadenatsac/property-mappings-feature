package postgresql

import (
	"context"
	"strings"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"iqnect.ai/api/internal/model"
)

func (r *postgresRepository) CreateTenant(ctx context.Context, tenant *model.Tenant) error {
	return execute(ctx, r.conn(ctx), createTenantSQL, pgx.NamedArgs{
		"id":                tenant.ID,
		"name":              tenant.Name,
		"logo":              tenant.Logo,
		"sso_email_domains": tenant.SSOEmailDomains,
		"created_by":        tenant.CreatedBy.ID,
		"expires_on":        tenant.ExpiresOn,
		"state":             tenant.State,
		"auto_create_users": tenant.AutoCreateUsers,
	})
}

func (r *postgresRepository) DeleteTenant(ctx context.Context, tenantId uuid.UUID) error {
	return execute(ctx, r.conn(ctx), deleteTenantSQL, pgx.NamedArgs{"id": tenantId})
}

func (r *postgresRepository) GetTenant(ctx context.Context, id uuid.UUID) (*model.Tenant, error) {
	return getOne[model.Tenant](ctx, r.conn(ctx), getTenantSQL, pgx.NamedArgs{"id": id})
}

func (r *postgresRepository) GetAllTenants(ctx context.Context, query model.Query) ([]model.Tenant, error) {
	// Columns need to be prefixed, as otherwise we'd get a postgres confused
	columnMap := map[string]string{
		"id":                "t.id",
		"name":              "t.name",
		"state":             "t.state",
		"created_by":        "u_created_by.display_name",
		"modified_by":       "u_modified_by.display_name",
		"created_on":        "t.created_on",
		"modified_on":       "t.modified_on",
		"auto_create_users": "t.auto_create_users",
	}
	queryStatements, namedArgs := query.GenerateSQLQuery(columnMap)

	return getMany[model.Tenant](ctx, r.conn(ctx), baseTenantSQL+queryStatements, namedArgs)
}

func (r *postgresRepository) GetTenantsForSSOEmailDomain(ctx context.Context, domain string) ([]model.Tenant, error) {
	return getMany[model.Tenant](ctx, r.conn(ctx), getTenantsByEmailDomainSQL, pgx.NamedArgs{"domain": strings.ToLower(domain)})
}

func (r *postgresRepository) GetAllSSOConfigurations(ctx context.Context, id uuid.UUID) ([]model.TenantSSOConfig, error) {
	return getMany[model.TenantSSOConfig](ctx, r.conn(ctx), getTenantSSOConfigsSQL, pgx.NamedArgs{"tenant_id": id})
}

func (r *postgresRepository) GetActiveSSOConfiguration(ctx context.Context, id uuid.UUID) (*model.TenantSSOConfig, error) {
	return getOne[model.TenantSSOConfig](ctx, r.conn(ctx), getTenantActiveSSOConfigSQL, pgx.NamedArgs{"tenant_id": id})
}

func (r *postgresRepository) CreateSSOConfiguration(ctx context.Context, config *model.TenantSSOConfig) error {
	return execute(ctx, r.conn(ctx), createTenantSSOConfigSQL, pgx.NamedArgs{
		"name":       config.Name,
		"tenant_id":  config.TenantID,
		"created_by": config.CreatedBy.ID,
		"config":     config.Config,
		"type":       config.Type,
		"state":      config.State,
	})
}

func (r *postgresRepository) UpdateSSOConfiguration(ctx context.Context, config *model.TenantSSOConfig) error {
	return execute(ctx, r.conn(ctx), updateTenantSSOConfigSQL, pgx.NamedArgs{
		"name":        config.Name,
		"tenant_id":   config.TenantID,
		"modified_by": config.ModifiedBy.ID,
		"config":      config.Config,
		"type":        config.Type,
		"state":       config.State,
	})
}

func (r *postgresRepository) UpdateTenant(ctx context.Context, tenant *model.Tenant) error {
	return execute(ctx, r.conn(ctx), updateTenantSQL, pgx.NamedArgs{
		"name":              tenant.Name,
		"sso_email_domains": tenant.SSOEmailDomains,
		"modified_by":       tenant.ModifiedBy.ID,
		"logo":              tenant.Logo,
		"state":             tenant.State,
		"expires_on":        tenant.ExpiresOn,
		"id":                tenant.ID,
		"auto_create_users": tenant.AutoCreateUsers,
	})
}

func (r *postgresRepository) GetSSOConfiguration(ctx context.Context, id uuid.UUID, name string) (*model.TenantSSOConfig, error) {
	return getOne[model.TenantSSOConfig](ctx, r.conn(ctx), getTenantSSOConfigSQL, pgx.NamedArgs{"tenant_id": id, "name": name})
}

func (r *postgresRepository) DeleteSSOConfiguration(ctx context.Context, id uuid.UUID, name string) error {
	return execute(ctx, r.conn(ctx), deleteTenantSSOConfigSQL, pgx.NamedArgs{"tenant_id": id, "name": name})
}

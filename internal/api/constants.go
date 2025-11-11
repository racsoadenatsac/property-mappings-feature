package api

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"iqnect.ai/api/internal/app"
)

// CORSPreflightMaxAge is the maximum time that the browser can cache a preflight request.
const CORSPreflightMaxAge = 10 * time.Minute

// Endpoint represents an API endpoint configuration.
type Endpoint struct {
	// Path describes how to reach this endpoint via http
	Path   string
	Method string
	// Authenticated is true if the endpoint requires authentication.
	Authenticated bool
	// UsesQdrant is true if the endpoint uses Qdrant for processing. Otherwise, the Qdrant client is not initialized.
	UsesQdrant bool
	// Handler is the function that will handle the request.
	// Note that the endpoint parameter is currently not really used, but it's there for future use.
	Handler func(app *app.Application, endpoint Endpoint) http.Handler
}

// Endpoints is a list of endpoints with handlers and dependencies.
var Endpoints = []Endpoint{
	// SSO Endpoints
	{
		Path:          "/sso/auth",
		Method:        http.MethodPost,
		Authenticated: false,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return SSOLogin(app.Services.SSO, endpoint)
		},
	},
	{
		Path:          "/sso/entitled",
		Method:        http.MethodPost,
		Authenticated: false,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return SSOEntitled(app.Services.SSO, endpoint)
		},
	},
	{
		Path:          "/sso/callback/oidc",
		Method:        http.MethodGet,
		Authenticated: false,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return OIDCCallback(app.Services.SSO, endpoint)
		},
	},
	{
		Path:          "/sso/logout",
		Method:        http.MethodPost,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return Logout(app.Services.SSO)
		},
	},
	{
		Path:          "/sso/callback/saml",
		Method:        http.MethodPost,
		Authenticated: false,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return SAMLCallback(app.Services.SSO, endpoint)
		},
	},
	{
		Path:          "/sso/vend",
		Method:        http.MethodGet,
		Authenticated: false,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return RedeemJWT(app.Services.SSO, endpoint)
		},
	},

	// OAuth Endpoints
	{
		Path:          "/oauth/token",
		Method:        http.MethodPost,
		Authenticated: false,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return OAuthToken(app.Services.OAuthServer, endpoint)
		},
	},
	{
		Path:          "/oauth/authorize",
		Method:        http.MethodPost,
		Authenticated: false,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return OAuthAuthorize(app.Services.OAuthServer, endpoint)
		},
	},

	// AI Endpoints
	{
		Path:          "/ai/index",
		Method:        http.MethodPost,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return IndexResource(app.Services.AI, endpoint)
		},
	},
	{
		Path:          "/ai/semantic-search",
		Method:        http.MethodPost,
		Authenticated: true,
		UsesQdrant:    true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return QueryIndex(app.Services.AI, endpoint)
		},
	},
	{
		Path:          "/ai/analyze",
		Method:        http.MethodPost,
		Authenticated: true,
		UsesQdrant:    true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return PreferHeaderAIOptions(ResourceAnalysis(app.Services.AI, endpoint))
		},
	},
	{
		Path:          "/ai/cached-analysis",
		Method:        http.MethodPost,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return ResourceCachedAnalysis(app.Services.AI, endpoint)
		},
	},
	{
		Path:          "/ai/resource-metrics",
		Method:        http.MethodPost,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return AIResourceMetrics(app.Services.AI, endpoint)
		},
	},
	{
		Path:          "/ai/decompose",
		Method:        http.MethodPost,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return PreferHeaderAIOptions(DecomposeResource(app.Services.AI, endpoint))
		},
	},
	{
		Path:          "/ai/refactor",
		Method:        http.MethodPost,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return PreferHeaderAIOptions(RefactorData(app.Services.AI, endpoint))
		},
	},
	{
		Path:          "/ai/task/{task_id}",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return GetAsyncTask(app.Services.AI, endpoint)
		},
	},

	// AI Configuration Endpoints
	{
		Path:          "/ai-configuration/prompt-templates",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return ListPromptTemplates(app.Services.AIConfiguration, endpoint)
		},
	},
	{
		Path:          "/ai-configuration/prompt-templates/{templateId}",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return GetPromptTemplate(app.Services.AIConfiguration, endpoint)
		},
	},
	{
		Path:          "/ai-configuration/prompt-templates",
		Method:        http.MethodPost,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return CreatePromptTemplate(app.Services.AIConfiguration, endpoint)
		},
	},
	{
		Path:          "/ai-configuration/prompt-templates/{templateId}",
		Method:        http.MethodPatch,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return UpdatePromptTemplate(app.Services.AIConfiguration, endpoint)
		},
	},
	{
		Path:          "/ai-configuration/prompt-templates/{templateId}",
		Method:        http.MethodDelete,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return DeletePromptTemplate(app.Services.AIConfiguration, endpoint)
		},
	},
	{
		Path:          "/ai-configuration/prompt-templates/for-type",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return GetTemplateForType(app.Services.AIConfiguration, endpoint)
		},
	},
	{
		Path:          "/ai-configuration/snippets",
		Method:        http.MethodPost,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return CreateSnippet(app.Services.AIConfiguration, endpoint)
		},
	},
	{
		Path:          "/ai-configuration/snippets",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return GetSnippets(app.Services.AIConfiguration, endpoint)
		},
	},
	{
		Path:          "/ai-configuration/snippets/{snippetId}",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return GetSnippet(app.Services.AIConfiguration, endpoint)
		},
	},
	{
		Path:          "/ai-configuration/snippets/{snippetId}",
		Method:        http.MethodPatch,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return UpdateSnippet(app.Services.AIConfiguration, endpoint)
		},
	},
	{
		Path:          "/ai-configuration/snippets/{snippetId}",
		Method:        http.MethodDelete,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return DeleteSnippet(app.Services.AIConfiguration, endpoint)
		},
	},
	{
		Path:          "/ai-configuration/providers",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return ListAIProviders(app.Services.AIConfiguration, endpoint)
		},
	},
	{
		Path:          "/ai-configuration/providers",
		Method:        http.MethodPost,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return CreateAIProvider(app.Services.AIConfiguration, endpoint)
		},
	},
	{
		Path:          "/ai-configuration/providers/{provider_id}",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return GetAIProvider(app.Services.AIConfiguration, endpoint)
		},
	},
	{
		Path:          "/ai-configuration/providers/{provider_id}",
		Method:        http.MethodPatch,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return UpdateAIProvider(app.Services.AIConfiguration, endpoint)
		},
	},
	{
		Path:          "/ai-configuration/providers/{provider_id}",
		Method:        http.MethodDelete,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return DeleteAIProvider(app.Services.AIConfiguration, endpoint)
		},
	},

	// Analysis Dashboard Endpoints
	{
		Path:          "/dashboards/analysis/projects",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return GetAnalysisDashboardProjects(app.Services.AnalysisDashboard, endpoint)
		},
	},
	{
		Path:          "/dashboards/analysis/projects/{project_id}",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return GetAnalysisDashboardProject(app.Services.AnalysisDashboard, endpoint)
		},
	},
	{
		Path:          "/dashboards/analysis/projects/{project_id}",
		Method:        http.MethodDelete,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return DeleteAnalysisDashboardProject(app.Services.AnalysisDashboard, endpoint)
		},
	},
	{
		Path:          "/dashboards/analysis/projects/{project_id}",
		Method:        http.MethodPatch,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return UpdateAnalysisDashboardProject(app.Services.AnalysisDashboard, endpoint)
		},
	},
	{
		Path:          "/dashboards/analysis/projects/{project_id}/metrics",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return GetProjectMetrics(app.Services.AnalysisDashboard, endpoint)
		},
	},
	{
		Path:          "/dashboards/analysis/projects",
		Method:        http.MethodPost,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return CreateAnalysisDashboardProject(app.Services.AnalysisDashboard, endpoint)
		},
	},
	{
		Path:          "/dashboards/analysis/projects/{project_id}/resource_shapes/{resource_shape_id}/metrics",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return PermanentRedirectTemplate("/dashboards/analysis/projects/{project_id}/resource-shapes/{resource_shape_id}/metrics")
		},
	},
	{
		Path:          "/dashboards/analysis/projects/{project_id}/resource_shapes/{resource_shape_id}/resources",
		Method:        http.MethodPost,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return PermanentRedirectTemplate("/dashboards/analysis/projects/{project_id}/resource-shapes/{resource_shape_id}/resources")
		},
	},
	{
		Path:          "/dashboards/analysis/projects/{project_id}/resource-shapes/{resource_shape_id}/metrics",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return GetExtResourceShapeMetrics(app.Services.AnalysisDashboard, endpoint)
		},
	},
	{
		Path:          "/dashboards/analysis/projects/{project_id}/resource-shapes/{resource_shape_id}/resources",
		Method:        http.MethodPost,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return QueryResourceMetrics(app.Services.AnalysisDashboard, endpoint)
		},
	},

	// Storage Endpoint
	{
		Path:          "/storage/download-url",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return GetDownloadURL(app.Services.Storage, endpoint)
		},
	},
	{
		Path:          "/storage/upload-url",
		Method:        http.MethodPost,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return UploadURL(app.Services.Storage, endpoint)
		},
	},

	// User Endpoints
	{
		Path:          "/users",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return ListUsers(app.Services.User, endpoint)
		},
	},
	{
		Path:          "/users/{user_id}",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return GetUser(app.Services.User, endpoint)
		},
	},
	{
		Path:          "/users/{user_id}",
		Method:        http.MethodPatch,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return UpdateUser(app.Services.User, endpoint)
		},
	},
	{
		Path:          "/users/{user_id}",
		Method:        http.MethodDelete,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return DeleteUser(app.Services.User, endpoint)
		},
	},
	{
		Path:          "/users",
		Method:        http.MethodPost,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return CreateUser(app.Services.User, endpoint)
		},
	},
	{
		Path:          "/users/bulk",
		Method:        http.MethodPost,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return CreateUserBulk(app.Services.User, endpoint)
		},
	},
	{
		Path:          "/users/{user_id}/settings",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return GetUserSettings(app.Services.User, endpoint)
		},
	},
	{
		Path:          "/users/{user_id}/settings",
		Method:        http.MethodPatch,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return UpdateUserSettings(app.Services.User, endpoint)
		},
	},
	{
		Path:          "/users/{user_id}/can-perform-action",
		Method:        http.MethodPost,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return CanPerformAction(app.Services.Permission, endpoint)
		},
	},

	// Tenant Endpoints
	{
		Path:          "/tenants",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return ListTenants(app.Services.Tenant, endpoint)
		},
	},
	{
		Path:          "/tenants",
		Method:        http.MethodPost,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return CreateTenant(app.Services.Tenant, endpoint)
		},
	},
	{
		Path:          "/tenants/{tenant_id}",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return GetTenant(app.Services.Tenant, endpoint)
		},
	},
	{
		Path:          "/tenants/{tenant_id}",
		Method:        http.MethodPatch,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return UpdateTenant(app.Services.Tenant, endpoint)
		},
	},
	{
		Path:          "/tenants/{tenant_id}",
		Method:        http.MethodDelete,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return DeleteTenant(app.Services.Tenant, endpoint)
		},
	},
	{
		Path:          "/tenants/{tenant_id}/sso",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return ListSSOConfigurations(app.Services.Tenant, endpoint)
		},
	},
	{
		Path:          "/tenants/{tenant_id}/sso",
		Method:        http.MethodPost,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return CreateSSOConfiguration(app.Services.Tenant, endpoint)
		},
	},
	{
		Path:          "/tenants/{tenant_id}/sso/{sso_name}",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return GetSSOConfiguration(app.Services.Tenant, endpoint)
		},
	},
	{
		Path:          "/tenants/{tenant_id}/sso/{sso_name}",
		Method:        http.MethodPatch,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return UpdateSSOConfiguration(app.Services.Tenant, endpoint)
		},
	},
	{
		Path:          "/tenants/{tenant_id}/sso/{sso_name}",
		Method:        http.MethodDelete,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return DeleteSSOConfiguration(app.Services.Tenant, endpoint)
		},
	},
	{
		Path:          "/tenants/{tenant_id}/send-usage-data-report",
		Method:        http.MethodPost,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return SendUsageDataReport(app.Services.Tenant, endpoint)
		},
	},

	// System Endpoints
	{
		Path:          "/systems",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return ListSystems(app.Services.System, endpoint)
		},
	},
	{
		Path:          "/systems",
		Method:        http.MethodPost,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return CreateSystem(app.Services.System, endpoint)
		},
	},
	{
		Path:          "/systems/{system_id}",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return GetSystem(app.Services.System, endpoint)
		},
	},
	{
		Path:          "/systems/{system_id}/configuration",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return GetSystemConfiguration(app.Services.System, endpoint)
		},
	},
	{
		Path:          "/systems/{system_id}/integration_credentials",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return PermanentRedirectTemplate("/systems/{system_id}/integration-credentials")
		},
	},
	{
		Path:          "/systems/{system_id}/integration-credentials",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return GetSystemIntegrationCredentials(app.Services.System, endpoint)
		},
	},
	{
		Path:          "/systems/{system_id}",
		Method:        http.MethodPatch,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return UpdateSystem(app.Services.System, endpoint)
		},
	},
	{
		Path:          "/systems/{system_id}",
		Method:        http.MethodDelete,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return DeleteSystem(app.Services.System, endpoint)
		},
	},
	// Permissions Endpoints
	{
		Path:          "/permissions/valid-entity-types",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return GetValidEntityTypes(app.Services.Permission, endpoint)
		},
	},
	{
		Path:          "/permissions/{entity_type}/{entity_id}",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return ListPermissions(app.Services.Permission, endpoint)
		},
	},
	{
		Path:          "/permissions/{entity_type}/{entity_id}/valid-actions",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return GetValidActions(app.Services.Permission, endpoint)
		},
	},
	{
		Path:          "/permissions/{entity_type}/{entity_id}/{permission_id}",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return GetPermission(app.Services.Permission, endpoint)
		},
	},
	{
		Path:          "/permissions/{entity_type}/{entity_id}",
		Method:        http.MethodPost,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return CreatePermission(app.Services.Permission, endpoint)
		},
	},
	{
		Path:          "/permissions/{entity_type}/{entity_id}/{permission_id}",
		Method:        http.MethodPatch,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return UpdatePermission(app.Services.Permission, endpoint)
		},
	},
	{
		Path:          "/permissions/{entity_type}/{entity_id}/{permission_id}",
		Method:        http.MethodDelete,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return DeletePermission(app.Services.Permission, endpoint)
		},
	},
	{
		Path:          "/permissions/can-perform-action",
		Method:        http.MethodPost,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return PermanentRedirectTemplate("/users/me/can-perform-action")
		},
	},
	{
		Path:          "/users/{user_id}/permissions",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return GetPermissionsForUser(app.Services.Permission, endpoint)
		},
	},
	{
		Path:          "/groups/{group_id}/permissions",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return GetPermissionsForGroup(app.Services.Permission, endpoint)
		},
	},
	// Groups Endpoints
	{
		Path:          "/groups",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return ListGroups(app.Services.Group, endpoint)
		},
	},
	{
		Path:          "/groups/{group_id}",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return GetGroup(app.Services.Group, endpoint)
		},
	},
	{
		Path:          "/groups",
		Method:        http.MethodPost,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return CreateGroup(app.Services.Group, endpoint)
		},
	},
	{
		Path:          "/groups/{group_id}",
		Method:        http.MethodPatch,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return UpdateGroup(app.Services.Group, endpoint)
		},
	},
	{
		Path:          "/groups/{group_id}",
		Method:        http.MethodDelete,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return DeleteGroup(app.Services.Group, endpoint)
		},
	},
	{
		Path:          "/ai-configuration/vocabularies/default/terms",
		Method:        http.MethodPost,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return AddVocabularyTerms(app.Services.Vocabulary, endpoint)
		},
	},
	{
		Path:          "/ai-configuration/vocabularies/default/terms",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return GetVocabularyTerms(app.Services.Vocabulary, endpoint)
		},
	},
	{
		Path:          "/ai-configuration/vocabularies/default/terms",
		Method:        http.MethodPatch,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return UpdateVocabularyTerm(app.Services.Vocabulary, endpoint)
		},
	},
	// Resource Shape Endpoints
	{
		Path:          "/resource-shapes",
		Method:        http.MethodPost,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return AddResourceShape(app.Services.ResourceShape, endpoint)
		},
	},
	{
		Path:          "/resource-shapes",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return GetTenantResourceShapes(app.Services.ResourceShape, endpoint)
		},
	},
	{
		Path:          "/resource-shapes/{resource_shape_id}",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return GetResourceShape(app.Services.ResourceShape, endpoint)
		},
	},
	{
		Path:          "/resource-shapes/{resource_shape_id}",
		Method:        http.MethodPatch,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return UpdateResourceShape(app.Services.ResourceShape, endpoint)
		},
	},
	{
		Path:          "/resource-shapes/{resource_shape_id}",
		Method:        http.MethodDelete,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return DeleteResourceShape(app.Services.ResourceShape, endpoint)
		},
	},
	// External Mapping Rule Endpoints
	{
		Path:          "/resource-shapes/mapping-rules",
		Method:        http.MethodPost,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return AddExternalMappingRule(app.Services.ResourceShape, endpoint)
		},
	},
	{
		Path:          "/resource-shapes/mapping-rules/{mapping_rule_id}",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return GetExternalMappingRule(app.Services.ResourceShape, endpoint)
		},
	},
	{
		Path:          "/resource-shapes/mapping-rules",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return SearchExternalMappingRules(app.Services.ResourceShape, endpoint)
		},
	},
	{
		Path:          "/resource-shapes/mapping-rules/{mapping_rule_id}",
		Method:        http.MethodPatch,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return UpdateExternalMappingRule(app.Services.ResourceShape, endpoint)
		},
	},
	{
		Path:          "/resource-shapes/mapping-rules/{mapping_rule_id}",
		Method:        http.MethodDelete,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return DeleteExternalMappingRule(app.Services.ResourceShape, endpoint)
		},
	},
	// Document structure task processing endpoints
	{
		Path:          "/documents/tasks",
		Method:        http.MethodPost,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return CreateDocumentTask(app.Services.Documents, endpoint)
		},
	},
	{
		Path:          "/documents/tasks/{task_id}",
		Method:        http.MethodGet,
		Authenticated: true,
		Handler: func(app *app.Application, endpoint Endpoint) http.Handler {
			return GetDocumentTask(app.Services.Documents, endpoint)
		},
	},
}

// Router creates a new chi router with all the endpoints registered.
// This function is used to create the router for the local server and the AWS Lambda.
func Router(app *app.Application, localServer bool) http.Handler {
	router := chi.NewRouter()
	if localServer {
		// Add a heartbeat endpoint
		router.Use(middleware.Heartbeat("/ping"))
	}

	// Recover from panics, using our own custom implementation
	router.Use(RecovererWith(!localServer))

	// The NotFound handler is a catch-all for any request that doesn't match
	router.NotFound(NotFound)
	// Catch any issues with double // in the URL
	router.Use(middleware.CleanPath)

	// the api spec must be kept up to date with
	// what's being deployed in AWS

	for _, endpoint := range Endpoints {
		handler := endpoint.Handler(app, endpoint)

		// Apply authentication middleware if required
		if endpoint.Authenticated {
			if localServer {
				// Locally, the authentication middleware is needed as the actual authentication needs to be validated
				handler = Authenticate(app.Services.SSO, app.Services.System, RequireAuthedUser(handler))
			} else {
				// In the AWS environment, the API Gateway does the authentication
				handler = RequireAuthedUser(handler)
			}
		}
		// NewRegexMapper QDrant if needed
		if endpoint.UsesQdrant {
			handler = WithQdrant(handler, *app)
		}

		// Register the route
		router.Method(endpoint.Method, endpoint.Path, handler)
	}
	if localServer {
		// Add file serving endpoint for storage files (requires auth)
		router.Get("/storage/download", func(w http.ResponseWriter, r *http.Request) {
			// Extract the key from the query parameters
			key := r.URL.Query().Get("key")
			if key == "" {
				http.Error(w, "Missing file key", http.StatusBadRequest)
				return
			}

			// Get the storage directory
			filePath := filepath.Join("iqnect_storage", key)

			// Check if file exists
			if _, err := os.Stat(filePath); os.IsNotExist(err) {
				http.Error(w, "File not found", http.StatusNotFound)
				return
			}

			// Serve the file
			http.ServeFile(w, r, filePath)
		})

		router.Put("/storage/upload", func(w http.ResponseWriter, r *http.Request) {
			// Extract the key from the query parameters
			key := r.URL.Query().Get("key")
			if key == "" {
				http.Error(w, "Missing file key", http.StatusBadRequest)
				return
			}

			// Ensure that the directory to store the file exists
			filePath := filepath.Join("iqnect_storage", key)
			if err := os.MkdirAll(filepath.Dir(filePath), 0755); err != nil {
				app.Logger.Error("Failed to create directory", "error", err)
				http.Error(w, "Directory creation failed", http.StatusInternalServerError)
				return
			}

			// Create the file
			file, err := os.Create(filePath)
			if err != nil {
				app.Logger.Error("Failed to create file", "error", err)
				http.Error(w, "File creation failed", http.StatusInternalServerError)
				return
			}
			defer file.Close()

			// Copy request body to file
			_, err = io.Copy(file, r.Body)
			if err != nil {
				app.Logger.Error("Failed to write file", "error", err)
				http.Error(w, "File write failed", http.StatusInternalServerError)
				return
			}

			w.WriteHeader(http.StatusCreated)
		})
	}

	// Add the middlewares that are always in: logger, request Id, and CORS
	return WithLogger(app.Logger, WithRequestID(LogRequests(WithCORSSupport(app.Services.System, router))))
}

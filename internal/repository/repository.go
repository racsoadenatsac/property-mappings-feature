package repository

import (
	"context"
	"time"

	"github.com/go-oauth2/oauth2/v4"
	"github.com/google/uuid"
	"iqnect.ai/api/internal/model"
)

type WithinTransactionCallback = func(tranTx context.Context) error

// EntitiesRepository combines all repository interfaces into a single interface
// This allows services to depend on a single repository interface while keeping the implementation organized in separate files
type EntitiesRepository interface {
	// WithinTransaction runs a function within a database transaction.
	//
	// If other repositories that implement the same interface are used within the callback, they should use the same
	// transaction context to ensure that they are part of the same transaction.
	// The transaction context is a child of the parent context.
	WithinTransaction(ctx context.Context, callback WithinTransactionCallback) error
	// Clean cleans out outdated entities from the repository.
	Clean(ctx context.Context)

	/* --- AI and Analysis repositories  --- */

	/* --- AI Provider repositories      --- */

	// CreateAIProvider creates and stores a new AI provider in the provided context.
	CreateAIProvider(ctx context.Context, provider *model.AIProvider) error
	// GetAIProvider retrieves an AI provider by its ID and tenant ID.
	GetAIProvider(ctx context.Context, tenantID, providerID uuid.UUID) (*model.AIProvider, error)
	// GetAIProvidersForTenant retrieves all AI providers for a tenant.
	GetAIProvidersForTenant(ctx context.Context, tenantID uuid.UUID) ([]model.AIProvider, error)
	// UpdateAIProvider updates an existing AI provider.
	UpdateAIProvider(ctx context.Context, provider *model.AIProvider) error
	// DeleteAIProvider deletes an AI provider by its ID.
	DeleteAIProvider(ctx context.Context, tenantID, providerID uuid.UUID) error

	// CreatePromptTemplate creates and stores a new AI prompt template in the provided context.
	CreatePromptTemplate(ctx context.Context, template *model.AIPromptTemplate) error
	// GetPromptTemplate retrieves and returns the AI prompt template by the provided template ID.
	GetPromptTemplate(ctx context.Context, templateId uuid.UUID) (*model.AIPromptTemplate, error)
	// DeletePromptTemplate deletes the AI prompt template by the provided template ID.
	DeletePromptTemplate(ctx context.Context, templateId uuid.UUID) error

	// GetTemplateForType gets the AI prompt template that should be used for the provided item type, inside the provided tenant
	GetTemplateForType(ctx context.Context, templateType model.AIPromptTemplateType, tenantId uuid.UUID, appliesTo model.AppliesTo) (*model.AIPromptTemplate, error)
	// GetTemplatesForTenant retrieves and returns all AI prompt templates for the provided tenant.
	GetTemplatesForTenant(ctx context.Context, tenantId uuid.UUID) ([]model.AIPromptTemplate, error)

	// UpdatePromptTemplate updates the AI prompt template with the provided template ID.
	UpdatePromptTemplate(ctx context.Context, template *model.AIPromptTemplate) error

	// CreateSnippet Create a new AI snippet for the tenant
	CreateSnippet(ctx context.Context, snippet *model.AISnippet) error
	// GetSnippet Get a specific AI snippet by ID
	GetSnippet(ctx context.Context, snippetId uuid.UUID) (*model.AISnippet, error)
	// UpdateSnippet Update an existing AI snippet
	UpdateSnippet(ctx context.Context, snippet *model.AISnippet) error
	// DeleteSnippet Delete an AI snippet
	DeleteSnippet(ctx context.Context, snippetId uuid.UUID) error
	// GetSnippetsForTenant retrieves all AI snippets associated with a specific tenant
	GetSnippetsForTenant(ctx context.Context, tenantId uuid.UUID) ([]model.AISnippet, error)

	// CreateSnapshot creates and stores a new AI analysis snapshot in the provided context.
	CreateSnapshot(ctx context.Context, snapshot *model.ResourceSnapshot) error
	// GetSnapshot retrieves and returns the AI analysis snapshot by the provided snapshot ID.
	GetSnapshot(ctx context.Context, systemID uuid.UUID, externalID, resourceHash string) (*model.ResourceSnapshot, error)
	// DeleteSnapshot deletes the AI analysis snapshot by the provided snapshot ID.
	DeleteSnapshot(ctx context.Context, snapshotId uuid.UUID) error

	// CreateAnalysis creates and stores a new AI analysis in the provided context.
	CreateAnalysis(ctx context.Context, analysis *model.ResourceAnalysisMetric) error
	// GetAnalysisForResource retrieves and returns the AI analysis for the provided external resource ID in the given system
	GetAnalysisForResource(ctx context.Context, systemID uuid.UUID, externalID string) ([]model.ResourceAnalysisMetric, error)
	// GetAnalysisForResources retrieves and returns the AI analysis for an array of provided system/resources
	GetAnalysisForResources(ctx context.Context, tenantID uuid.UUID, resources []model.SystemResource) ([]model.ResourceMetricResult, error)
	// GetAnalysisForResourceAtHash retrieves and returns the AI analysis for the provided external resource ID at the given hash in the given system
	GetAnalysisForResourceAtHash(ctx context.Context, systemID uuid.UUID, externalID, resourceHash string) ([]model.ResourceAnalysisMetric, error)

	GetAnalysisForResourcesInProjectWithShape(ctx context.Context, tenantID uuid.UUID, intervalStart time.Time, intervalEnd time.Time, projectID uuid.UUID, extResourceShapeID uuid.UUID, resources []model.SystemResource) ([]model.ResourceMetricResult, error)
	// GetAggregateForExtResourceShapes retrieves and returns the AI analysis metric aggregates for the provided external resource shape ids. Note that only one overall aggregate is returned for all the shapes.
	GetAggregateForExtResourceShapes(ctx context.Context, tenantID uuid.UUID, intervalStart time.Time, intervalEnd time.Time, projectID uuid.UUID, extResourceShapeIDs []uuid.UUID) ([]model.AnalysisMetricAggregate, error)
	// GetPerExtResourceShapeAggregate retrieves and returns the AI analysis metric aggregates for the provided external resource shape ids in the given interval. Note that individual aggregates are returned for each shape.
	GetPerExtResourceShapeAggregate(ctx context.Context, tenantID uuid.UUID, intervalStart time.Time, intervalEnd time.Time, extResourceShapes []uuid.UUID) ([]model.AnalysisMetricExtResourceShapeAggregate, error)
	// IsShapeConfiguredForContinuousAnalysis ShouldResourceShapeBeAnalyzed checks if the resource shape should be analyzed as part of continuous analysis. This effectively checks if the shape is part of any user's dashboard
	IsShapeConfiguredForContinuousAnalysis(ctx context.Context, tenantID uuid.UUID, systemID uuid.UUID, systemResourceShapeID string) (bool, error)
	// GetConfiguredShapesForContinuousAnalysisByProject retrieves all the projects and their configured resource shapes for continuous analysis
	GetConfiguredShapesForContinuousAnalysisByProject(ctx context.Context, tenantID uuid.UUID, systemID uuid.UUID) ([]model.ProjectWithContinuousAnalysis, error)

	// Async AI Request repositories

	// CreateAsyncAITask creates and stores a new async AI request in the provided context.
	CreateAsyncAITask(ctx context.Context, request *model.AsyncAITask) error
	// GetAsyncAITask retrieves an async AI request by its ID.
	GetAsyncAITask(ctx context.Context, id uuid.UUID) (*model.AsyncAITask, error)
	// GetAsyncAITaskByPayloadHash retrieves an async AI request by its payload hash.
	GetAsyncAITaskByPayloadHash(ctx context.Context, taskType model.AsyncAITaskType, payloadHash string) (*model.AsyncAITask, error)
	// UpdateAsyncAITask updates an existing async AI request.
	UpdateAsyncAITask(ctx context.Context, request *model.AsyncAITask) error
	// GetPendingAsyncAITasks retrieves all pending async AI requests (not resolved).
	GetPendingAsyncAITasks(ctx context.Context, limit int) ([]model.AsyncAITask, error)
	// MarkAsyncAITaskInProgress marks an async AI request as actively processing.
	MarkAsyncAITaskInProgress(ctx context.Context, id uuid.UUID) error
	// MarkAsyncAITaskResolved marks an async AI request as resolved with the provided response.
	MarkAsyncAITaskResolved(ctx context.Context, id uuid.UUID, response []byte) error
	// MarkAsyncAITaskFailed marks an async AI request as failed with the provided error detail.
	MarkAsyncAITaskFailed(ctx context.Context, id uuid.UUID, errorDetail string) error
	// GetPendingAsyncAITasksByProvider retrieves all pending async AI requests for a specific provider.
	GetPendingAsyncAITasksByProvider(ctx context.Context, provider string, limit int) ([]model.AsyncAITask, error)
	// DeleteAsyncAITask deletes an async AI request by its ID.
	DeleteAsyncAITask(ctx context.Context, id uuid.UUID) error

	/* --- Authentication and Authorization repositories --- */

	oauth2.ClientStore
	// CreateOAuthClient creates and stores the new client information
	CreateOAuthClient(ctx context.Context, client model.OAuth2Client) error
	// DeleteOAuthClientByID deletes the client information by id
	DeleteOAuthClientByID(ctx context.Context, id string) error
	// GetAllOAuthClients GetByID retrieves and returns client information for all clients
	GetAllOAuthClients(ctx context.Context) ([]model.OAuth2Client, error)
	// GetAllOAuthClientsByTenant retrieves and returns client information by tenant id
	GetAllOAuthClientsByTenant(ctx context.Context, tenantId uuid.UUID) ([]model.OAuth2Client, error)

	oauth2.TokenStore

	// CreateAuthorizedAction inserts a new authorized action entry.
	CreateAuthorizedAction(ctx context.Context, action *model.AuthorizedActionCreateDTO) error

	// CreateAndGetAuthorizedActions inserts a new authorized action entry with specific permissions.
	// This method allows specifying a group ID, authorized action, entity type, and an optional expiration time.
	// It returns the updated authorized actions for the user or nil if there was an error.
	CreateAndGetAuthorizedActions(ctx context.Context, action *model.AuthorizedActionCreateDTO) ([]model.AuthorizedActionDTO, error)

	// DeleteAuthorizedAction removes an authorized action by its ID.
	DeleteAuthorizedAction(ctx context.Context, actionID uuid.UUID) error

	// UpdateAuthorizedAction updates only the expires_on field for an authorized action by its ID.
	UpdateAuthorizedAction(ctx context.Context, action *model.AuthorizedActionUpdateDTO) error

	// GetActionsForEntity retrieves actions for a specified tenant/resource combination.
	// This method effectively returns what are the authorized actions where a given entity is mentioned.
	// note that this does not include wildcard actions that are not specific to the entity.
	// If that is wanted, entity parameter should be set to "*".
	GetActionsForEntity(ctx context.Context, tenantID uuid.UUID, entityType, entity string) ([]model.AuthorizedActionDTO, error)

	// GetActionsForUser retrieves what the specified user is authorized to do.
	// note that this does not include wildcard actions that are not specific to the user
	// or actions that they are authorized to do through groups.
	GetActionsForUser(ctx context.Context, userID uuid.UUID) ([]model.AuthorizedActionDTO, error)

	// GetActionsForGroup retrieves what the specified group is authorized to do.
	GetActionsForGroup(ctx context.Context, groupID uuid.UUID) ([]model.AuthorizedActionDTO, error)

	// GetAllActionsForUser retrieves what the specified user is authorized to do, including
	// actions that they are authorized to do through groups.
	GetAllActionsForUser(ctx context.Context, userID uuid.UUID) ([]model.AuthorizedActionDTO, error)

	// CreateRedirectState creates a new redirect state entry
	CreateRedirectState(ctx context.Context, state *model.RedirectState) error
	// DeleteRedirectState deletes a redirect state entry
	DeleteRedirectState(ctx context.Context, requestId string) error
	// GetRedirectState retrieves a redirect state entry
	GetRedirectState(ctx context.Context, requestId string) (*model.RedirectState, error)

	// CreateVendableJWT Creates a new vendable JWT in the database that can be redeemed later.
	CreateVendableJWT(context.Context, *model.VendableJWT) error
	// RedeemVendableJWT Redeems a vendable JWT and returns the actual JWT, then deletes the vendable JWT.
	RedeemVendableJWT(context.Context, string) (*model.VendableJWT, error)
	// UpdateVendableJWT a vendable JWT from the database.
	UpdateVendableJWT(context.Context, *model.VendableJWT) error
	// GetVendableJWT Retrieves a vendable JWT from the database by its ID.
	GetVendableJWT(ctx context.Context, jwtId string) (*model.VendableJWT, error)

	/* --- Core entity repositories --- */

	// CreateSystem Creates a new system as stores it using the provided system object.
	CreateSystem(ctx context.Context, system *model.System) error
	// DeleteSystem Deletes a system by its ID.
	DeleteSystem(ctx context.Context, systemId uuid.UUID) error
	// GetSystem Retrieves a system from the database by its ID.
	GetSystem(ctx context.Context, systemId uuid.UUID) (*model.System, error)
	// GetAllSystems Retrieves all systems created in the database, with pagination
	GetAllSystems(ctx context.Context, query model.Query) ([]model.System, error)
	// GetAllSystemsForTenant Retrieves all systems created in the database for a given tenant, with pagination
	GetAllSystemsForTenant(ctx context.Context, tenantId uuid.UUID, offset, limit int32) ([]model.System, error)
	// GetSystemForOrigin Retrieves a system from the database that match the provided origin.
	GetSystemForOrigin(ctx context.Context, origin string) (*model.System, error)
	// UpdateSystem Updates a system in the database using the provided system object.
	UpdateSystem(ctx context.Context, system *model.System) error
	// IsSystemOriginAllowed Checks if the provided origin is allowed (present anywhere in the allowed origins list)
	IsSystemOriginAllowed(ctx context.Context, origin string) (bool, error)
	// GetImageInference Hashes and fetches cached inference of images
	GetImageInference(ctx context.Context, systemID uuid.UUID, hash string) (*model.ImageInference, error)
	CacheImageInference(ctx context.Context, image *model.ImageInference) error

	UpdateResourceDataCache(ctx context.Context, cache *model.ResourceDataCache) error
	GetResourceDataCache(ctx context.Context, systemID uuid.UUID, externalResourceID string) (*model.ResourceDataCache, error)
	DeleteResourceDataCache(ctx context.Context, systemID uuid.UUID, externalResourceID string) error

	// CreateTenant Creates a new tenant using the provided tenant object. Returns the created tenant object.
	CreateTenant(ctx context.Context, tenant *model.Tenant) error
	// DeleteTenant Deletes a tenant by its ID.
	DeleteTenant(ctx context.Context, tenantId uuid.UUID) error
	// GetTenant Retrieves a tenant by its ID.
	GetTenant(ctx context.Context, tenantId uuid.UUID) (*model.Tenant, error)
	// GetAllTenants Retrieves all tenants, with pagination
	GetAllTenants(ctx context.Context, query model.Query) ([]model.Tenant, error)
	// GetTenantsForSSOEmailDomain Retrieves tenants that have the provided email domain configured for SSO.
	GetTenantsForSSOEmailDomain(ctx context.Context, domain string) ([]model.Tenant, error)
	// GetAllSSOConfigurations Retrieves all SSO configuration for a tenant
	GetAllSSOConfigurations(ctx context.Context, id uuid.UUID) ([]model.TenantSSOConfig, error)
	// GetActiveSSOConfiguration Retrieves the active SSO configuration for a tenant
	GetActiveSSOConfiguration(ctx context.Context, id uuid.UUID) (*model.TenantSSOConfig, error)
	// GetSSOConfiguration Retrieves an SSO configuration for a tenant
	GetSSOConfiguration(ctx context.Context, id uuid.UUID, name string) (*model.TenantSSOConfig, error)
	// CreateSSOConfiguration Creates a new SSO configuration for a tenant
	CreateSSOConfiguration(ctx context.Context, config *model.TenantSSOConfig) error
	// UpdateSSOConfiguration Updates an existing SSO configuration for a tenant
	UpdateSSOConfiguration(ctx context.Context, config *model.TenantSSOConfig) error
	// DeleteSSOConfiguration Deletes an existing SSO configuration for a tenant
	DeleteSSOConfiguration(ctx context.Context, id uuid.UUID, name string) error
	// UpdateTenant a tenant using the provided tenant object.
	UpdateTenant(ctx context.Context, tenant *model.Tenant) error

	// CreateUser creates a new user entry
	CreateUser(ctx context.Context, user *model.UserCreateDTO) error
	// CreateActiveJWT creates a new active user mapped to a vendable jwt token
	CreateActiveJWT(ctx context.Context, jwtId string, userId uuid.UUID, expiresOn time.Time) error
	// DeleteUser deletes a user entry
	DeleteUser(ctx context.Context, id uuid.UUID) error
	// DeleteActiveJWT Deletes the active user and its associated jwt token
	DeleteActiveJWT(ctx context.Context, jwtId string) error
	// GetUser retrieves a user entry, based on its unique identifier
	GetUser(ctx context.Context, id uuid.UUID) (*model.User, error)
	// GetUserForTenantWithSSO retrieves an enabled user entry, based on its unique identifier and tenant
	// Used in the SSO flow to get the user based on the SSO ID
	GetUserForTenantWithSSO(ctx context.Context, tenantId uuid.UUID, ssoId string) (*model.User, error)
	// GetUserForTenantWithEmailOrSSO retrieves an enabled user entry, based on its unique identifier and tenant
	GetUserForTenantWithEmailOrSSO(ctx context.Context, tenantId uuid.UUID, ssoId, email string) (*model.User, error)
	// GetUserForActiveJWT retrieves a user entry based on the active JWT token
	GetUserForActiveJWT(ctx context.Context, jwtId string) (*model.User, error)
	// GetAllUsers retrieves all user entries in the system
	GetAllUsers(ctx context.Context, query model.Query) ([]model.User, error)
	// GetAllUsersForTenant retrieves all user entries in the system for a given tenant
	GetAllUsersForTenant(ctx context.Context, tenantId uuid.UUID, offset, limit int32) ([]model.User, error)
	// UpdateUser updates the data of a user entry, based on its unique identifier
	UpdateUser(ctx context.Context, user *model.UserUpdateDTO) error
	// CreateUsersBulk creates multiple user entries in a single transaction, returning the created entries
	CreateUsersBulk(ctx context.Context, users []model.UserCreateDTO) []model.UserCreateResponseDTO

	// User Analysis Dashboard Resource Shape methods

	// SetUserAnalysisDashboardResourceShapesForProject sets the resource shape subscriptions for a user and project
	SetUserAnalysisDashboardResourceShapesForProject(ctx context.Context, userID, projectID uuid.UUID, externalResourceShapeIDs []uuid.UUID) error
	// DeleteUserAnalysisDashboardResourceShapesForProject removes all resource shape subscriptions for a user and project
	DeleteUserAnalysisDashboardResourceShapesForProject(ctx context.Context, userID, projectID uuid.UUID) error
	// GetUserAnalysisDashboardSubscriptions gets all analysis dashboard subscriptions for a user
	GetUserAnalysisDashboardSubscriptions(ctx context.Context, userID, tenantID uuid.UUID) ([]model.UserAnalysisDashboardResourceShape, error)

	// CreateGroup creates a new group entry.
	CreateGroup(ctx context.Context, group *model.GroupCreateDTO) error

	// UpdateGroup updates a group entry, typically to modify the name or other details.
	UpdateGroup(ctx context.Context, group *model.GroupUpdateDTO) error

	// DeleteGroup removes a group entry based on its unique identifier.
	DeleteGroup(ctx context.Context, groupID uuid.UUID) error

	// AddGroupMember adds a user as a member to a group.
	AddGroupMember(ctx context.Context, groupID, userID uuid.UUID) error

	// AddEveryoneGroupMember adds a user to the "everyone" group of the tenant.
	AddEveryoneGroupMember(ctx context.Context, tenantId, userId uuid.UUID) error

	// RemoveGroupMember removes a user from a group based on group and user identifiers.
	RemoveGroupMember(ctx context.Context, groupID, userID uuid.UUID) error

	// SetGroupMembers sets the group members in bulk, overwriting any existing members.
	SetGroupMembers(ctx context.Context, groupID uuid.UUID, members []uuid.UUID) error

	// GetGroup retrieves a group entry based on its unique identifier.
	GetGroup(ctx context.Context, groupID uuid.UUID) (*model.GroupDTO, error)

	// GetAllGroupsForTenant retrieves all group entries for a given tenant.
	GetAllGroupsForTenant(ctx context.Context, tenantID uuid.UUID) ([]model.GroupDTO, error)

	// GetGroupsForUser retrieves all group entries for a given user.
	GetGroupsForUser(ctx context.Context, userID uuid.UUID) ([]model.GroupReferenceDTO, error)

	CreateProject(ctx context.Context, project *model.Project) error
	GetProject(ctx context.Context, id uuid.UUID) (*model.Project, error)
	GetProjectByName(ctx context.Context, tenantID uuid.UUID, name string) (*model.Project, error)
	DeleteProject(ctx context.Context, id uuid.UUID) error
	UpdateProject(ctx context.Context, project *model.Project) error

	// CreateExternalProject creates and stores a new external resource shape in the provided context.
	CreateExternalProject(ctx context.Context, externalProject *model.ExternalProject) error
	GetExternalProjectByExternalID(ctx context.Context, systemID uuid.UUID, externalID string) (*model.ExternalProject, error)
	GetExternalProject(ctx context.Context, id uuid.UUID) (*model.ExternalProject, error)
	// DeleteExternalProject deletes the external resource shape by the provided shape ID.
	DeleteExternalProject(ctx context.Context, id uuid.UUID) error
	// UpdateExternalProject updates the external resource shape in the provided context.
	UpdateExternalProject(ctx context.Context, externalProject *model.ExternalProject) error

	// GetProjectsWithExternalProjectsAndResourceShapes retrieves a set of projects with their external projects and resource shapes.
	GetProjectsWithExternalProjectsAndResourceShapes(ctx context.Context, ids []uuid.UUID) ([]model.ProjectWithExternalProjectsAndResourceShapes, error)

	/* --- Content and Configuration repositories --- */
	CreateResourceShape(ctx context.Context, shape *model.ResourceShape) error
	GetResourceShape(ctx context.Context, id uuid.UUID) (*model.ResourceShape, error)
	GetResourceShapeByName(ctx context.Context, tenantID uuid.UUID, name string) (*model.ResourceShape, error)
	GetTenantResourceShapes(ctx context.Context, tenantID uuid.UUID) ([]model.ResourceShape, error)
	UpdateResourceShape(ctx context.Context, shape *model.ResourceShape) error
	DeleteResourceShape(ctx context.Context, id uuid.UUID) error

	// CreateExternalResourceShape creates and stores a new external resource shape in the provided context.
	CreateExternalResourceShape(ctx context.Context, shape *model.ExternalResourceShape) error
	GetExternalResourceShapeByExternalID(ctx context.Context, systemID uuid.UUID, systemShapeID string) (*model.ExternalResourceShape, error)
	GetExternalResourceShape(ctx context.Context, id uuid.UUID) (*model.ExternalResourceShape, error)
	// DeleteExternalResourceShape deletes the external resource shape by the provided shape ID.
	DeleteExternalResourceShape(ctx context.Context, id uuid.UUID) error
	UpdateExternalResourceShape(ctx context.Context, shape *model.ExternalResourceShape) error

	// ExternalResourceShapeMappingRule CRUD
	CreateExternalMappingRule(ctx context.Context, rule *model.ExternalMappingRule) error
	GetExternalMappingRule(ctx context.Context, id uuid.UUID) (*model.ExternalMappingRule, error)
	GetExternalMappingRulesBySystemID(ctx context.Context, systemID uuid.UUID) ([]model.ExternalMappingRule, error)
	GetExternalMappingRulesByResourceShapeID(ctx context.Context, resourceShapeID uuid.UUID) ([]model.ExternalMappingRule, error)
	GetExternalMappingRulesBySystemIDResourceShapeID(ctx context.Context, systemID uuid.UUID, resourceShapeID uuid.UUID) ([]model.ExternalMappingRule, error)
	UpdateExternalMappingRule(ctx context.Context, rule *model.ExternalMappingRule) error
	DeleteExternalMappingRule(ctx context.Context, id uuid.UUID) error

	// PropertyMapping CRUD
	CreatePropertyMapping(ctx context.Context, mapping *model.PropertyMapping) error
	CreatePropertyMappings(ctx context.Context, mappings []model.PropertyMapping) error
	GetPropertyMapping(ctx context.Context, id uuid.UUID) (*model.PropertyMapping, error)
	GetPropertyMappingsByMappingRuleID(ctx context.Context, mappingRuleID uuid.UUID) ([]model.PropertyMapping, error)
	UpdatePropertyMapping(ctx context.Context, mapping *model.PropertyMapping) error
	DeletePropertyMapping(ctx context.Context, id uuid.UUID) error
	DeletePropertyMappingsByMappingRuleID(ctx context.Context, mappingRuleID uuid.UUID) error

	CreateTerm(ctx context.Context, term *model.VocabularyTerm) error
	CreateTerms(ctx context.Context, terms []model.VocabularyTerm) error
	UpdateTerm(ctx context.Context, term *model.VocabularyTerm) error
	DeleteTerm(ctx context.Context, id uuid.UUID) error
	GetTerm(ctx context.Context, id uuid.UUID) (*model.VocabularyTerm, error)
	GetAllTerms(ctx context.Context, tenantID uuid.UUID, limit, offset int) ([]model.VocabularyTerm, error)
	SearchTerms(ctx context.Context, tenantID uuid.UUID, terms []string, limit, offset int) ([]model.VocabularyTerm, error)
	GetTermHistory(ctx context.Context, id uuid.UUID, limit, offset int) ([]model.VocabularyTermHistory, error)

	/* --- Document processing task management --- */
	CreateDocumentTask(ctx context.Context, task *model.DocumentTask) error
	GetDocumentTask(ctx context.Context, id uuid.UUID) (*model.DocumentTask, error)
	UpdateDocumentTask(ctx context.Context, task *model.DocumentTask) error

	/* --- Audit repository --- */

	// CreateAIUsageAudit creates a new AI analysis audit entry
	CreateAIUsageAudit(ctx context.Context, audit *model.AIUsageAudit) error

	CreateFeatureAudit(ctx context.Context, audit *model.FeatureAudit) error

	// GetLoginHistory returns the login history for the given offset and limit, across the entire system, ordered by login time.
	GetLoginHistory(ctx context.Context, offset, limit int32) ([]model.UserLoginHistory, error)

	GetTenantUsageData(ctx context.Context, tenantID uuid.UUID, from time.Time, to time.Time) ([]model.TenantUsageDataEvent, error)

	// GetLoginHistoryForUser returns the login history for the given user, across the entire system, ordered by login time.
	GetLoginHistoryForUser(ctx context.Context, userId uuid.UUID, offset, limit int32) ([]model.UserLoginHistory, error)
	// CreateUserLogin creates a new login history entry for the given user.
	CreateUserLogin(ctx context.Context, login *model.UserLoginHistory) error
}

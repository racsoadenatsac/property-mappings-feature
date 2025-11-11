package authz

import (
	"fmt"
	"sort"
	"time"

	"github.com/go-playground/validator/v10"
	"github.com/google/uuid"
)

// EntityType is a type-safe enumeration of entity types
type EntityType string

const (
	AnyEntity                    EntityType = "*"
	TenantEntity                 EntityType = "tenant"
	SystemEntity                 EntityType = "system"
	UserEntity                   EntityType = "user"
	ProjectEntity                EntityType = "project"
	GroupEntity                  EntityType = "group"
	DocumentTaskEntity           EntityType = "document_task"
	VocabularyTermEntity         EntityType = "vocabulary_term"
	ResourceShapeEntity          EntityType = "ResourceShape"
	ResourceShapeExternalMapping EntityType = "ResourceShapeExternalMapping"
	AIPromptTemplateEntity       EntityType = "AIPromptTemplate"
	AISnippetEntity              EntityType = "AISnippet"
	AIProviderEntity             EntityType = "AIProvider"
)

func (e EntityType) String() string {
	return string(e)
}

// ActionType is a type-safe enumeration of action types
type ActionType string

const AnyAction ActionType = "*"

// Tenant-specific actions
const (
	TenantDisable             = "TenantDisable"
	TenantUpdateSSOConfig     = "TenantUpdateSSOConfig"
	TenantGenerateUsageReport = "TenantGenerateUsageReport"
	// TenantAIActionsDebug Enables a user to switch on AI actions debugging for a tenant (ai-dry-run, ai-trace)
	TenantAIActionsDebug = "TenantAIActionsDebug"
)

// System-specific actions
const (
	// SystemLogin is a special action used to check if a user is allowed to "login" from that system
	SystemLogin                      = "SystemLogin"
	SystemAIAnalyze                  = "SystemAIAnalyze"
	SystemAIDecompose                = "SystemAIDecompose"
	SystemAIRefactor                 = "SystemAIRefactor"
	SystemAISemanticSearch           = "SystemAISemanticSearch"
	SystemAIIndex                    = "SystemAIIndex"
	SystemReadIntegrationCredentials = "SystemReadIntegrationCredentials"
	SystemTriggerIndexing            = "SystemTriggerIndexing"
)

// User-specific actions
const (
	UserDisable = "UserDisable"
)

const (
	ProjectMetrics = "ProjectMetrics"
)

// Group-specific actions
const ()

const (
	EntityCreate            = "EntityCreate"
	EntityManagePermissions = "EntityManagePermissions"
	EntityRead              = "EntityRead"
	EntityUpdate            = "EntityUpdate"
	EntityDelete            = "EntityDelete"
)

// validActions is a map to define allowed actions for each entity type
var validActions = map[EntityType][]ActionType{
	AnyEntity:                    {AnyAction},
	TenantEntity:                 {AnyAction, EntityCreate, EntityManagePermissions, EntityRead, EntityUpdate, TenantDisable, TenantUpdateSSOConfig, TenantGenerateUsageReport, TenantAIActionsDebug},
	SystemEntity:                 {AnyAction, EntityCreate, EntityManagePermissions, EntityRead, SystemLogin, EntityUpdate, EntityDelete, SystemAIAnalyze, SystemAIDecompose, SystemAIRefactor, SystemAISemanticSearch, SystemAIIndex, SystemReadIntegrationCredentials, SystemTriggerIndexing},
	UserEntity:                   {AnyAction, EntityCreate, EntityManagePermissions, EntityRead, EntityUpdate, UserDisable},
	ProjectEntity:                {AnyAction, EntityCreate, EntityManagePermissions, EntityRead, EntityUpdate, EntityDelete, ProjectMetrics},
	GroupEntity:                  {AnyAction, EntityCreate, EntityManagePermissions, EntityRead, EntityUpdate, EntityDelete},
	VocabularyTermEntity:         {AnyAction, EntityCreate, EntityManagePermissions, EntityRead, EntityUpdate, EntityDelete},
	ResourceShapeEntity:          {AnyAction, EntityCreate, EntityManagePermissions, EntityRead, EntityUpdate, EntityDelete},
	ResourceShapeExternalMapping: {AnyAction, EntityCreate, EntityManagePermissions, EntityRead, EntityUpdate, EntityDelete},
	AIPromptTemplateEntity:       {AnyAction, EntityCreate, EntityManagePermissions, EntityRead, EntityUpdate, EntityDelete},
	AISnippetEntity:              {AnyAction, EntityCreate, EntityManagePermissions, EntityRead, EntityUpdate, EntityDelete},
	AIProviderEntity:             {AnyAction, EntityCreate, EntityManagePermissions, EntityRead, EntityUpdate, EntityDelete},
	DocumentTaskEntity:           {AnyAction, EntityCreate, EntityManagePermissions, EntityRead},
}

// Action represents a specific permission assigned to a user or group
// defining the allowed action, type of entity it applies to, and optionally
// a specific EntityID for targeted access control.
// Wildcards (*) are supported for Action, EntityType and EntityID.
type Action struct {
	ID         uuid.UUID  `json:"id,omitempty"  validate:"omitempty,uuid"`  // Unique identifier for the action, used for logging and auditing
	Action     ActionType `json:"action" validate:"required"`               // The action the user is allowed to perform, e.g., "read", "update". Also supports a wildcard.
	EntityType EntityType `json:"entity_type" validate:"required"`          // The Type of the entity this action applies to, e.g., "system". Also supports a wildcard.
	EntityID   string     `json:"entity_id,omitempty" validate:"omitempty"` // Optional specific entity ID, or "*" for all entities of the type
	TenantID   string     `json:"tenant_id" validate:"required"`            // Identifier for which tenant this action belongs to. A wildcard (*) can be used to mark it as applying for all tenants
	ExpiresOn  *time.Time `json:"expires_on,omitempty"`                     // The date and time when the action expires and is no longer valid. Nil means it never expires
}

// Group represents a group that the user may be a member of, which grants
// additional permissions through authorized actions. Useful for managing
// permissions at a group level.
type Group struct {
	GroupID           uuid.UUID `json:"group_id" validate:"required,uuid"`           // Unique identifier for the group, used for logging and auditing
	AuthorizedActions []Action  `json:"authorized_actions" validate:"required,dive"` // List of actions the group is allowed to perform on entities
}

// User represents an individual user with a unique ID, tenant association,
// and both direct and group-based authorized actions. Useful for managing
// permissions specific to a user within a tenant.
type User struct {
	UserID            uuid.UUID `json:"user_id" validate:"required,uuid"`           // Unique identifier for the user, used for logging and auditing
	TenantID          uuid.UUID `json:"tenant_id" validate:"required,uuid"`         // Tenant to which the user belongs, used for tenant-based access control
	AuthorizedActions []Action  `json:"authorizedActions" validate:"required,dive"` // List of direct actions the user is allowed to perform on entities
	Groups            []Group   `json:"groups" validate:"required,dive"`            // List of groups the user belongs to, providing additional actions
}

// Entity represents the thing on which a user is attempting to perform
// an action. Used as the target of authorization checks.
type Entity struct {
	ID       string     `json:"id,omitempty" validate:"omitempty"`  // Unique identifier for the entity, used for logging and auditing
	Type     EntityType `json:"type" validate:"required"`           // Type of the entity, e.g., "system", defining the context of the action
	TenantID uuid.UUID  `json:"tenant_id" validate:"required,uuid"` // Tenant association of the entity, used for tenant-based access control
}

// Input represents the input for an authorization check, including
// the user attempting the action, the action itself, and the target entity.
type Input struct {
	User   User       `json:"user" validate:"required"`   // The user attempting the action
	Action ActionType `json:"action" validate:"required"` // The action the user is attempting to perform, e.g., "read", "update"
	Entity Entity     `json:"entity" validate:"required"` // The target entity on which the action is attempted
}

// Result holds the outcome of an authorization check, including whether access
// is allowed and the reasons for allowing or denying access, useful for logging.
type Result struct {
	Allow  bool   // True if the action is authorized; false otherwise
	Reason string // The reason for the authorization decision
}

// GetValidActions returns a list of valid actions for a given entity type and entity ID.
func GetValidActions(entityType EntityType, entityID string) []ActionType {
	if entityType == AnyEntity && entityID == "*" {
		return []ActionType{AnyAction}
	} else if entityID == "*" {
		return validActions[entityType]
	} else {
		// Specific entity ID, then return everything in that entity type, without the Create action (filter it out)
		actions := validActions[entityType]
		filteredActions := make([]ActionType, 0, len(actions))
		for _, action := range actions {
			if action != EntityCreate {
				filteredActions = append(filteredActions, action)
			}
		}
		return filteredActions
	}
}

// IsEntityTypeValid checks if the provided entity type is valid.
func IsEntityTypeValid(entityType string) bool {
	return validActions[EntityType(entityType)] != nil
}

// GetValidEntityTypes returns the list of entity types that support permissions.
func GetValidEntityTypes() []EntityType {
	types := make([]EntityType, 0, len(validActions))
	for entityType := range validActions {
		if entityType == AnyEntity {
			continue
		}
		types = append(types, entityType)
	}

	sort.Slice(types, func(i, j int) bool {
		return types[i] < types[j]
	})

	return types
}

// isActionAllowedForEntity checks if a specific action is allowed for a given entity type.
func isActionAllowedForEntity(entityType EntityType, action ActionType) (bool, []ActionType) {
	allowedActions, ok := validActions[entityType]
	if !ok {
		return false, nil
	}
	if entityType == "*" {
		return true, allowedActions
	}

	// Check if action is allowed or if AnyAction is supported for this entity type.
	for _, validAction := range allowedActions {
		if action == validAction {
			return true, allowedActions
		}
	}
	return false, allowedActions
}

// validateInput ensures that the Action in Input is valid for the given EntityType in Entity.
func validateInput(fl validator.StructLevel) {
	input := fl.Current().Interface().(Input)

	isValid, allowedActions := isActionAllowedForEntity(input.Entity.Type, input.Action)
	if !isValid {
		fl.ReportError(input.Action, "Action", "action", fmt.Sprintf("Invalid action '%s': allowed actions for entity type '%s': %v", input.Action, input.Entity.Type, allowedActions), "")
	}
}

// validateAction ensures that the ActionType is valid for the given EntityType within the Action struct.
func validateAction(fl validator.StructLevel) {
	action := fl.Current().Interface().(Action)

	isValid, allowedActions := isActionAllowedForEntity(action.EntityType, action.Action)
	if !isValid {
		fl.ReportError(action.Action, "Action", "action", fmt.Sprintf("Invalid action '%s': allowed actions for entity type '%s': %v", action.Action, action.EntityType, allowedActions), "")
	}
}

var validate *validator.Validate

// NewRegexMapper the validator and register struct-level validation for Input and Action.
func init() {
	validate = validator.New()

	// Register custom validations for Input and Action types
	validate.RegisterStructValidation(validateInput, Input{})
	validate.RegisterStructValidation(validateAction, Action{})
}

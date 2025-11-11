package model

import (
	"time"

	"github.com/google/uuid"
)

// User contains information about users within the tenants.
// Note that even system administrator user accounts also need to exist as user definitions.
// Additionally, a `SYSTEM` user is created to represent the system itself.
type User struct {
	ID          uuid.UUID     `db:"id" json:"id"`                       // Unique identifier for each user, IQNECT maintained
	TenantID    uuid.UUID     `db:"tenant_id" json:"tenant_id"`         // Identifier of the tenant to which the user belongs
	SSOID       string        `db:"sso_id" json:"sso_id"`               // Identifier retrieved from the SSO config associated with the tenant. Must be unique within the tenant.
	DisplayName string        `db:"display_name" json:"display_name"`   // Display name of the user. Usually a full name retrieved from the SSO provider
	Email       string        `db:"email" json:"email"`                 // Email address of the user
	State       UserState     `db:"state" json:"state"`                 // Current state of the user around its capability to login
	CreatedOn   time.Time     `db:"created_on" json:"created_on"`       // Timestamp when the user was created
	ModifiedOn  time.Time     `db:"modified_on" json:"modified_on"`     // Timestamp when the user was last modified
	CreatedBy   UserReference `db:"created_by" json:"created_by"`       // Data about the user who created this record
	ModifiedBy  UserReference `db:"modified_by" json:"modified_by"`     // Data about the user who last modified this record
	LastLoginOn time.Time     `db:"last_login_on" json:"last_login_on"` // Timestamp when this user last logged in
	Settings    UserSettings  `db:"settings" json:"settings"`           // User-specific settings
}

// UserCreateDTO is a data transfer object used to create a new user.
type UserCreateDTO struct {
	ID          uuid.UUID    `db:"id" json:"id"`
	TenantID    uuid.UUID    `db:"tenant_id" json:"tenant_id"`
	SSOID       string       `db:"sso_id" json:"sso_id"`
	DisplayName string       `db:"display_name" json:"display_name"`
	Email       string       `db:"email" json:"email"`
	State       UserState    `db:"state" json:"state"`
	CreatedBy   uuid.UUID    `db:"created_by" json:"created_by"`
	Settings    UserSettings `db:"settings" json:"settings"`
}

// UserCreateResponseDTO represents the result of a bulk user creation attempt, including any errors.
type UserCreateResponseDTO struct {
	UserCreateDTO
	Error error
}

// UserUpdateDTO is a data transfer object used to update an existing user.
type UserUpdateDTO struct {
	ID          uuid.UUID    `db:"id" json:"id"`
	SSOID       string       `db:"sso_id" json:"sso_id"`
	DisplayName string       `db:"display_name" json:"display_name"`
	Email       string       `db:"email" json:"email"`
	State       UserState    `db:"state" json:"state"`
	ModifiedBy  uuid.UUID    `db:"modified_by" json:"modified_by"`
	Settings    UserSettings `db:"settings" json:"settings"`
}

// UserReference is a simplified version of the User struct that is used in references to users.
type UserReference struct {
	ID          uuid.UUID `json:"id"`
	DisplayName string    `json:"display_name"`
	TenantID    uuid.UUID `json:"tenant_id"`
	Email       string    `json:"email"`
	UserState   UserState `json:"state"`
}
// UserSettings contains user-specific settings
type UserSettings map[string]interface{}

// UserAnalysisDashboardResourceShape represents a user's subscription to a specific external resource shape within a project
type UserAnalysisDashboardResourceShape struct {
	ID                      uuid.UUID `db:"id" json:"id"`                                                 // Unique identifier for the subscription
	UserID                  uuid.UUID `db:"user_id" json:"user_id"`                                       // Reference to the user who subscribed
	ProjectID               uuid.UUID `db:"project_id" json:"project_id"`                                 // Reference to the project containing the resource shape
	ExternalResourceShapeID uuid.UUID `db:"external_resource_shape_id" json:"external_resource_shape_id"` // Reference to the external resource shape
	CreatedOn               time.Time `db:"created_on" json:"created_on"`                                 // Timestamp when the subscription was created
}

// NewDefaultUserSettings creates a new UserSettings struct with default values
func NewDefaultUserSettings() UserSettings {
	return UserSettings{
		"analysis_dashboard": map[string]interface{}{
			"resource_view": "EXPANDED",
		},
	}
}

// UserState represents the state of the user.
type UserState string

const (
	UserStateEnabled  UserState = "ENABLED"  // The user account is enabled and the user is allowed to login
	UserStateDisabled UserState = "DISABLED" // The user account is disabled and the user is not allowed to login
)

// Different compares the DisplayName and Email fields of the user with another user.
func (u *User) Different(other *User) bool {
	return u.DisplayName != other.DisplayName || u.Email != other.Email || u.SSOID != other.SSOID
}

func (u *User) Enabled() bool {
	return u.State == UserStateEnabled
}

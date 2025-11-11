package dto

import "github.com/google/uuid"

type SSORedeemRequest struct {
	AuthorizationHeader string `json:"-"`
	Origin              string `json:"origin"`
}

type SSORedeemResponse struct {
	JWT string `json:"jwt"`
}

type SSOEntitledRequest struct {
	Origin       string `json:"origin" validate:"omitempty"`
	SystemUserID string `json:"system_user_id" validate:"required"`
	EmailAddress string `json:"email_address,omitempty" validate:"omitempty,email"`
}

type SSOLoginRequest struct {
	AuthorizationHeader string     `json:"-"`
	RequestID           string     `json:"request_id"`
	Origin              string     `json:"origin"`
	RedirectURL         string     `json:"redirect_url" validate:"required,url"`
	EmailAddress        string     `json:"email_address,omitempty" validate:"omitempty,email"`
	TenantID            *uuid.UUID `json:"tenant_id,omitempty" validate:"omitempty,uuid"`
}

type SSOLoginResponse struct {
	RedirectURL  string            `json:"redirect_url,omitempty"`
	TemporaryJWT string            `json:"temporary_jwt,omitempty"`
	Tenants      []SSOTenantOption `json:"tenants,omitempty"`
}

type SSOOIDCCallbackRequest struct {
	Parameters map[string]string `json:"parameters"`
	UserAgent  string            `json:"user_agent"`
}

type SSOSAMLCallbackRequest struct {
	Body      string `json:"body"`
	UserAgent string `json:"user_agent"`
}

type SSOCallbackResponse struct {
	RedirectURL string `json:"redirect_url"`
}

type AuthCheckRequest struct {
	Origin string
	JWT    string
}

type SSOTenantOption struct {
	ID   uuid.UUID `json:"id"`
	Name string    `json:"name"`
	Logo []byte    `json:"logo,omitempty"`
}

package model

import (
	"time"

	"github.com/google/uuid"
	"iqnect.ai/api/internal/mergeutil"
)

// AIProvider represents an AI provider configuration.
type AIProvider struct {
	ID          uuid.UUID        `db:"id" json:"id"`                   // Unique identifier for each AI provider instance
	TenantID    uuid.UUID        `db:"tenant_id" json:"tenant_id"`     // Identifier of the tenant this provider belongs to
	Name        string           `db:"name" json:"name"`               // Human-readable name for this provider instance
	Description string           `db:"description" json:"description"` // Optional description of the provider
	Type        AIProviderType   `db:"type" json:"type"`               // Type of the AI provider (e.g., OpenAI, IQNECT)
	Config      AIProviderConfig `db:"config" json:"config"`           // Provider-specific configuration
	CreatedOn   time.Time        `db:"created_on" json:"created_on"`   // Timestamp when the provider was created
	ModifiedOn  time.Time        `db:"modified_on" json:"modified_on"` // Timestamp when the provider was last modified
	CreatedBy   UserReference    `db:"created_by" json:"created_by"`   // Data about the user who created this record
	ModifiedBy  UserReference    `db:"modified_by" json:"modified_by"` // Data about the user who last modified this record
}

// AIProviderType represents the type of AI provider.
type AIProviderType string

const (
	AIProviderTypeOpenAI AIProviderType = "OPENAI"
	AIProviderTypeIQNECT AIProviderType = "IQNECT"
)

type AIProviderCapability int

const (
	AIProviderCapabilityLLM AIProviderCapability = iota
	AIProviderCapabilityEmbedding
)

type AIProviderEmbedderConfig struct {
	Supported bool                   `json:"supported"`        // Whether the provider supports embeddings
	Config    map[string]interface{} `json:"config,omitempty"` // Additional configuration fields
}

type AIProviderLLMConfig struct {
	Supported    bool                   `json:"supported"`        // Whether the provider supports LLM operations
	DefaultModel string                 `json:"default_model"`    // Default model to use
	Config       map[string]interface{} `json:"config,omitempty"` // Additional configuration fields
}

// AIProviderConfig represents the provider-specific configuration.
// This is stored as JSONB in the database and can contain different fields
// depending on the provider type.
type AIProviderConfig struct {
	// Authentication / connectivity
	APIKey string `json:"api_key,omitempty"` // API key (sensitive)
	URL    string `json:"url,omitempty"`     // Custom base URL

	// Configuration for specific capabilities
	LLM      AIProviderLLMConfig      `json:"llm"`      // LLM capability configuration
	Embedder AIProviderEmbedderConfig `json:"embedder"` // Embedding capability configuration
}

func (c *AIProviderConfig) Merge(newConfig *AIProviderConfig) error {
	if newConfig == nil {
		return nil
	}

	return mergeutil.Merge(c, newConfig)
}

// GetSafeConfig returns a copy of the configuration with sensitive fields redacted.
// This is useful for API responses where we don't want to expose API keys.
func (p *AIProvider) GetSafeConfig() AIProviderConfig {
	safe := p.Config

	// Redact sensitive fields
	if safe.APIKey != "" {
		safe.APIKey = "***REDACTED***"
	}

	return safe
}

// SupportsCapability returns true if the provider exposes the supplied capability.
func (p *AIProvider) SupportsCapability(cap AIProviderCapability) bool {
	switch cap {
	case AIProviderCapabilityLLM:
		return p.Config.LLM.Supported
	case AIProviderCapabilityEmbedding:
		return p.Config.Embedder.Supported
	default:
		return false
	}
}

package llm

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/zendev-sh/goai"
	"github.com/zendev-sh/goai/provider/compat"

	"github.com/calionauta/gogogo/config"
)

const defaultProviderTimeoutSeconds = 30

// ErrProviderUnavailable is returned when no matching or fallback LLM provider
// is configured in the registry.
var ErrProviderUnavailable = errors.New("llm: no provider configured")

// ProviderConfig describes one named OpenAI-compatible model backend from
// AI_PROVIDERS (remote API or local server such as Ollama/vLLM).
type ProviderConfig struct {
	ID             string `json:"id"`
	Label          string `json:"label"`
	BaseURL        string `json:"baseUrl"`
	Key            string `json:"key"`
	Model          string `json:"model"`
	TimeoutSeconds int    `json:"timeoutSeconds,omitempty"`
}

// PublicOption is the credential-free provider metadata safe to render in UI
// dropdowns or return from public APIs.
type PublicOption struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Model string `json:"model"`
}

// CompletionRequest holds parameters for a single non-streaming completion call.
type CompletionRequest struct {
	ProviderID  string
	System      string
	Prompt      string
	MaxTokens   int
	Temperature *float64
}

// Registry resolves named LLM providers and runs OpenAI-compatible completions.
type Registry struct {
	providers []ProviderConfig
	byID      map[string]ProviderConfig
	defaultID string
}

// ParseProviders builds a Registry from an AI_PROVIDERS JSON array and an
// optional AI_DEFAULT provider id. Entries missing id, baseUrl, or model are
// skipped cleanly.
func ParseProviders(rawJSON, defaultID string) (*Registry, error) {
	r := &Registry{
		byID:      make(map[string]ProviderConfig),
		defaultID: strings.TrimSpace(defaultID),
	}
	rawJSON = strings.TrimSpace(rawJSON)
	if rawJSON == "" {
		return r, nil
	}
	var decoded []ProviderConfig
	if err := json.Unmarshal([]byte(rawJSON), &decoded); err != nil {
		return nil, fmt.Errorf("llm: decode AI_PROVIDERS: %w", err)
	}
	for _, p := range decoded {
		p.ID = strings.TrimSpace(p.ID)
		p.Label = strings.TrimSpace(p.Label)
		p.BaseURL = strings.TrimRight(strings.TrimSpace(p.BaseURL), "/")
		p.Model = strings.TrimSpace(p.Model)
		if p.ID == "" || p.BaseURL == "" || p.Model == "" {
			continue
		}
		if p.Label == "" {
			p.Label = p.ID
		}
		if p.TimeoutSeconds <= 0 {
			p.TimeoutSeconds = defaultProviderTimeoutSeconds
		}
		if _, dup := r.byID[p.ID]; dup {
			continue
		}
		r.byID[p.ID] = p
		r.providers = append(r.providers, p)
	}
	return r, nil
}

// NewRegistry builds a Registry from AI_PROVIDERS + AI_DEFAULT, falling back to
// a single "default" provider synthesized from GOAI_* when AI_PROVIDERS is unset
// or yields no usable entries and goaiKey is non-empty.
func NewRegistry(providersJSON, defaultID, goaiKey, goaiBaseURL, goaiModel string) (*Registry, error) {
	reg, err := ParseProviders(providersJSON, defaultID)
	if err != nil {
		return nil, err
	}
	if len(reg.providers) == 0 && strings.TrimSpace(goaiKey) != "" {
		baseURL := strings.TrimSpace(goaiBaseURL)
		if baseURL == "" {
			baseURL = DefaultBaseURL
		}
		modelID := strings.TrimSpace(goaiModel)
		if modelID == "" {
			modelID = DefaultModel
		}
		p := ProviderConfig{
			ID:             "default",
			Label:          "Default (" + modelID + ")",
			BaseURL:        strings.TrimRight(baseURL, "/"),
			Key:            goaiKey,
			Model:          modelID,
			TimeoutSeconds: defaultProviderTimeoutSeconds,
		}
		reg.providers = []ProviderConfig{p}
		reg.byID[p.ID] = p
		if reg.defaultID == "" {
			reg.defaultID = p.ID
		}
	}
	return reg, nil
}

// NewRegistryFromConfig constructs a Registry from loaded application config.
func NewRegistryFromConfig(cfg *config.Config) (*Registry, error) {
	if cfg == nil {
		return ParseProviders("", "")
	}
	return NewRegistry(
		cfg.GoAI.ProvidersJSON,
		cfg.GoAI.DefaultProvider,
		cfg.GoAI.APIKey,
		cfg.GoAI.BaseURL,
		cfg.GoAI.Model,
	)
}

// PublicOptions returns non-secret provider metadata in declared order.
func (r *Registry) PublicOptions() []PublicOption {
	if r == nil || len(r.providers) == 0 {
		return nil
	}
	out := make([]PublicOption, 0, len(r.providers))
	for _, p := range r.providers {
		out = append(out, PublicOption{
			ID:    p.ID,
			Label: p.Label,
			Model: p.Model,
		})
	}
	return out
}

// Resolve selects preferredID when configured, otherwise the configured
// default provider, otherwise the first configured provider.
func (r *Registry) Resolve(preferredID string) (ProviderConfig, bool) {
	if r == nil || len(r.providers) == 0 {
		return ProviderConfig{}, false
	}
	if id := strings.TrimSpace(preferredID); id != "" {
		if p, ok := r.byID[id]; ok {
			return p, true
		}
	}
	if r.defaultID != "" {
		if p, ok := r.byID[r.defaultID]; ok {
			return p, true
		}
	}
	return r.providers[0], true
}

// Complete runs a non-streaming completion against the resolved provider using
// OpenAI-compatible /chat/completions via GoAI.
func (r *Registry) Complete(ctx context.Context, req CompletionRequest) (string, error) {
	p, ok := r.Resolve(req.ProviderID)
	if !ok {
		return "", ErrProviderUnavailable
	}
	compatOpts := []compat.Option{compat.WithBaseURL(p.BaseURL)}
	if p.Key != "" {
		compatOpts = append(compatOpts, compat.WithAPIKey(p.Key))
	}
	m := compat.Chat(p.Model, compatOpts...)

	genOpts := []goai.Option{
		goai.WithPrompt(req.Prompt),
		goai.WithTimeout(time.Duration(p.TimeoutSeconds) * time.Second),
	}
	if req.System != "" {
		genOpts = append(genOpts, goai.WithSystem(req.System))
	}
	if req.MaxTokens > 0 {
		genOpts = append(genOpts, goai.WithMaxOutputTokens(req.MaxTokens))
	}
	if req.Temperature != nil {
		genOpts = append(genOpts, goai.WithTemperature(*req.Temperature))
	}
	res, err := goai.GenerateText(ctx, m, genOpts...)
	if err != nil {
		return "", fmt.Errorf("llm: complete (%s): %w", p.ID, WithAuthHint(err))
	}
	return res.Text, nil
}

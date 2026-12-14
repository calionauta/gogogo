package llm

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/calionauta/gogogo/config"
)

func openAICompatStub(t *testing.T, reply string, captureAuth *string) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if captureAuth != nil {
			*captureAuth = r.Header.Get("Authorization")
		}
		_, _ = io.ReadAll(r.Body)
		w.Header().Set("Content-Type", "application/json")
		resp := map[string]any{
			"id":    "chatcmpl-test",
			"model": "stub-model",
			"choices": []map[string]any{
				{
					"index":         0,
					"message":       map[string]any{"role": "assistant", "content": reply},
					"finish_reason": "stop",
				},
			},
			"usage": map[string]any{"prompt_tokens": 5, "completion_tokens": 3, "total_tokens": 8},
		}
		_ = json.NewEncoder(w).Encode(resp)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestProvidersRegistryParseResolveAndPublicOptions(t *testing.T) {
	pKey := "secret-" + "value-1"
	raw := `[
		{"id":"groq","label":"Groq Llama","baseUrl":"https://api.groq.com/openai/v1/","key":"` + pKey + `",
		 "model":"llama-3.3-70b-versatile"},
		{"id":"local","label":"Ollama Local","baseUrl":"http://127.0.0.1:11434/v1","key":"",
		 "model":"qwen2.5:7b","timeoutSeconds":10}
	]`
	reg, err := ParseProviders(raw, "local")
	if err != nil {
		t.Fatalf("ParseProviders: %v", err)
	}

	opts := reg.PublicOptions()
	if len(opts) != 2 || opts[0].ID != "groq" || opts[1].ID != "local" {
		t.Fatalf("PublicOptions = %+v, want [groq local]", opts)
	}
	encoded, err := json.Marshal(opts)
	if err != nil {
		t.Fatalf("marshal public options: %v", err)
	}
	if strings.Contains(string(encoded), pKey) || strings.Contains(string(encoded), "127.0.0.1") {
		t.Fatalf("PublicOptions leaked secret or baseUrl: %s", encoded)
	}

	if got, ok := reg.Resolve(""); !ok || got.ID != "local" {
		t.Fatalf("Resolve(\"\") = (%+v, %v), want local", got, ok)
	}
	if got, ok := reg.Resolve("groq"); !ok || got.ID != "groq" {
		t.Fatalf("Resolve(\"groq\") = (%+v, %v), want groq", got, ok)
	}
	if got, ok := reg.Resolve("missing"); !ok || got.ID != "local" {
		t.Fatalf("Resolve(\"missing\") = (%+v, %v), want default local", got, ok)
	}
}

func TestRegistryFallbackToGOAIAndEmpty(t *testing.T) {
	emptyReg, err := NewRegistry("", "", "", "", "")
	if err != nil {
		t.Fatalf("empty NewRegistry: %v", err)
	}
	if _, ok := emptyReg.Resolve(""); ok {
		t.Fatal("empty registry unexpectedly resolved a provider")
	}
	_, cerr := emptyReg.Complete(context.Background(), CompletionRequest{Prompt: "hi"})
	if !errors.Is(cerr, ErrProviderUnavailable) {
		t.Fatalf("empty Complete err = %v, want ErrProviderUnavailable", cerr)
	}

	cfg := &config.Config{
		GoAI: config.GoAIConfig{
			APIKey:  "goai-" + "stub-key",
			BaseURL: "https://example.invalid/v1",
			Model:   "gpt-4o-mini",
		},
	}
	reg, err := NewRegistryFromConfig(cfg)
	if err != nil {
		t.Fatalf("NewRegistryFromConfig: %v", err)
	}
	p, ok := reg.Resolve("")
	if !ok || p.ID != "default" || p.Model != "gpt-4o-mini" {
		t.Fatalf("GOAI fallback resolved = (%+v, %v), want default gpt-4o-mini", p, ok)
	}
}

func TestRegistryCompleteHitsSelectedProvider(t *testing.T) {
	var authDefault, authLocal string
	srvDefault := openAICompatStub(t, "answer-default", &authDefault)
	srvLocal := openAICompatStub(t, "answer-local", &authLocal)

	tok := "sk-" + "stub-123"
	raw := `[
		{"id":"cloud","label":"Cloud","baseUrl":"` + srvDefault.URL + `","key":"` + tok + `","model":"m-cloud"},
		{"id":"local","label":"Local","baseUrl":"` + srvLocal.URL + `","key":"","model":"m-local"}
	]`
	reg, err := NewRegistry(raw, "cloud", "", "", "")
	if err != nil {
		t.Fatalf("NewRegistry: %v", err)
	}

	got1, err := reg.Complete(context.Background(), CompletionRequest{
		System: "concise helper",
		Prompt: "summarize votes",
	})
	if err != nil || got1 != "answer-default" {
		t.Fatalf("default Complete = (%q, %v), want answer-default", got1, err)
	}
	if authDefault != "Bearer "+tok {
		t.Fatalf("cloud Authorization = %q, want Bearer token", authDefault)
	}

	temp := 0.2
	got2, err := reg.Complete(context.Background(), CompletionRequest{
		ProviderID:  "local",
		Prompt:      "ping",
		MaxTokens:   32,
		Temperature: &temp,
	})
	if err != nil || got2 != "answer-local" {
		t.Fatalf("override Complete = (%q, %v), want answer-local", got2, err)
	}
	if authLocal != "" {
		t.Fatalf("keyless local provider sent Authorization header %q", authLocal)
	}
}

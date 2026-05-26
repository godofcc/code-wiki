package ai

import (
	"context"
	"testing"
	"time"
)

func TestNewService_Defaults(t *testing.T) {
	svc := NewService(Config{
		Provider: ProviderOpenAI,
		APIKey:   "test-key",
	})
	if svc.model != "gpt-4o-mini" {
		t.Errorf("expected gpt-4o-mini, got %s", svc.model)
	}
	if svc.maxTokens != 4096 {
		t.Errorf("expected 4096 max tokens, got %d", svc.maxTokens)
	}
	if svc.baseURL != "https://api.openai.com/v1" {
		t.Errorf("expected openai base url, got %s", svc.baseURL)
	}
}

func TestNewService_AnthropicDefaults(t *testing.T) {
	svc := NewService(Config{
		Provider: ProviderAnthropic,
		APIKey:   "test-key",
	})
	if svc.model != "claude-sonnet-4-20250514" {
		t.Errorf("expected claude model, got %s", svc.model)
	}
	if svc.baseURL != "https://api.anthropic.com/v1" {
		t.Errorf("expected anthropic base url, got %s", svc.baseURL)
	}
}

func TestExplain_NoAPIKey(t *testing.T) {
	svc := NewService(Config{
		Provider: ProviderOpenAI,
		APIKey:   "",
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_, err := svc.Explain(ctx, ExplainRequest{
		SymbolName: "test",
		Code:       "fun test() {}",
		Language:   "kotlin",
	})
	if err == nil {
		t.Fatal("expected error with empty API key")
	}
}

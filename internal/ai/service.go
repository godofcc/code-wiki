package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"time"
)

type Provider string

const (
	ProviderOpenAI    Provider = "openai"
	ProviderAnthropic Provider = "anthropic"
)

type Service struct {
	apiKey      string
	provider    Provider
	model       string
	baseURL     string
	httpClient  *http.Client
	maxTokens   int
}

type Config struct {
	Provider  Provider
	APIKey    string
	Model     string
	BaseURL   string
	MaxTokens int
}

func NewService(cfg Config) *Service {
	baseURL := cfg.BaseURL
	if baseURL == "" {
		switch cfg.Provider {
		case ProviderOpenAI:
			baseURL = "https://api.openai.com/v1"
		case ProviderAnthropic:
			baseURL = "https://api.anthropic.com/v1"
		}
	}
	model := cfg.Model
	if model == "" {
		switch cfg.Provider {
		case ProviderOpenAI:
			model = "gpt-4o-mini"
		case ProviderAnthropic:
			model = "claude-sonnet-4-20250514"
		}
	}
	maxTokens := cfg.MaxTokens
	if maxTokens == 0 {
		maxTokens = 4096
	}
	return &Service{
		apiKey:     cfg.APIKey,
		provider:   cfg.Provider,
		model:      model,
		baseURL:    baseURL,
		maxTokens:  maxTokens,
		httpClient: &http.Client{Timeout: 120 * time.Second},
	}
}

func NewServiceFromEnv() *Service {
	apiKey := os.Getenv("AI_API_KEY")
	provider := Provider(os.Getenv("AI_PROVIDER"))
	if provider == "" {
		provider = ProviderOpenAI
	}
	return NewService(Config{
		Provider:  provider,
		APIKey:    apiKey,
		Model:     os.Getenv("AI_MODEL"),
		BaseURL:   os.Getenv("AI_BASE_URL"),
		MaxTokens: 0,
	})
}

type ExplainRequest struct {
	SymbolName string
	FilePath   string
	Code       string
	Language   string
}

type ExplainResponse struct {
	Explanation string `json:"explanation"`
	SymbolName  string `json:"symbol_name"`
}

type SummarizeRequest struct {
	FilePath string
	Code     string
	Language string
}

type SummarizeResponse struct {
	Summary string `json:"summary"`
	FilePath string `json:"file_path"`
}

type QuestionRequest struct {
	Question string
	Context   string
	Language string
}

type QuestionResponse struct {
	Answer string `json:"answer"`
}

func (s *Service) Explain(ctx context.Context, req ExplainRequest) (*ExplainResponse, error) {
	prompt := fmt.Sprintf("Explain the following %s code symbol in Chinese. Focus on what it does, its parameters, return value, and how it fits into the larger system.\n\nSymbol: %s\nFile: %s\n\nCode:\n```\n%s\n```\n\nProvide a clear, concise explanation suitable for developers who are new to this codebase.", req.Language, req.SymbolName, req.FilePath, req.Code)

	resp, err := s.chat(ctx, prompt)
	if err != nil {
		return nil, fmt.Errorf("explain: %w", err)
	}
	return &ExplainResponse{
		Explanation: resp,
		SymbolName:  req.SymbolName,
	}, nil
}

func (s *Service) Summarize(ctx context.Context, req SummarizeRequest) (*SummarizeResponse, error) {
	prompt := fmt.Sprintf("Summarize the following %s code file in Chinese. Describe its purpose, main components, key functions, and how it fits into the project.\n\nFile: %s\n\nCode:\n```\n%s\n```\n\nProvide a concise summary suitable for documentation.", req.Language, req.FilePath, req.Code)

	resp, err := s.chat(ctx, prompt)
	if err != nil {
		return nil, fmt.Errorf("summarize: %w", err)
	}
	return &SummarizeResponse{
		Summary:  resp,
		FilePath: req.FilePath,
	}, nil
}

func (s *Service) Answer(ctx context.Context, req QuestionRequest) (*QuestionResponse, error) {
	prompt := fmt.Sprintf(`You are an expert code assistant helping developers understand a codebase. Answer the following question in Chinese based on the provided context.

Context:
%s

Question: %s

Provide a detailed, accurate answer with code references where appropriate.`, req.Context, req.Question)

	resp, err := s.chat(ctx, prompt)
	if err != nil {
		return nil, fmt.Errorf("answer: %w", err)
	}
	return &QuestionResponse{Answer: resp}, nil
}

func (s *Service) chat(ctx context.Context, prompt string) (string, error) {
	switch s.provider {
	case ProviderOpenAI:
		return s.chatOpenAI(ctx, prompt)
	case ProviderAnthropic:
		return s.chatAnthropic(ctx, prompt)
	default:
		return s.chatOpenAI(ctx, prompt)
	}
}

func (s *Service) chatOpenAI(ctx context.Context, prompt string) (string, error) {
	reqBody := map[string]interface{}{
		"model": s.model,
		"messages": []map[string]string{
			{"role": "system", "content": "You are a helpful code assistant. Respond in Chinese (Simplified). Be concise and accurate."},
			{"role": "user", "content": prompt},
		},
		"max_tokens": s.maxTokens,
	}
	body, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", s.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+s.apiKey)

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("API error %d: %s", resp.StatusCode, string(respBody))
	}

	var result map[string]interface{}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return "", fmt.Errorf("parse response: %w", err)
	}

	choices, ok := result["choices"].([]interface{})
	if !ok || len(choices) == 0 {
		return "", fmt.Errorf("no choices in response")
	}

	choice, ok := choices[0].(map[string]interface{})
	if !ok {
		return "", fmt.Errorf("invalid choice format")
	}

	message, ok := choice["message"].(map[string]interface{})
	if !ok {
		return "", fmt.Errorf("invalid message format")
	}

	content, ok := message["content"].(string)
	if !ok {
		return "", fmt.Errorf("invalid content format")
	}

	return strings.TrimSpace(content), nil
}

func (s *Service) chatAnthropic(ctx context.Context, prompt string) (string, error) {
	reqBody := map[string]interface{}{
		"model":      s.model,
		"max_tokens": s.maxTokens,
		"system":     "You are a helpful code assistant. Respond in Chinese (Simplified). Be concise and accurate.",
		"messages": []map[string]string{
			{"role": "user", "content": prompt},
		},
	}
	body, err := json.Marshal(reqBody)
	if err != nil {
		return "", fmt.Errorf("marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, "POST", s.baseURL+"/messages", bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", s.apiKey)
	req.Header.Set("anthropic-version", "2023-06-01")

	resp, err := s.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("send request: %w", err)
	}
	defer resp.Body.Close()

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("API error %d: %s", resp.StatusCode, string(respBody))
	}

	var result map[string]interface{}
	if err := json.Unmarshal(respBody, &result); err != nil {
		return "", fmt.Errorf("parse response: %w", err)
	}

	contentArr, ok := result["content"].([]interface{})
	if !ok || len(contentArr) == 0 {
		return "", fmt.Errorf("no content in response")
	}

	contentBlock, ok := contentArr[0].(map[string]interface{})
	if !ok {
		return "", fmt.Errorf("invalid content block format")
	}

	text, ok := contentBlock["text"].(string)
	if !ok {
		return "", fmt.Errorf("invalid text format")
	}

	return strings.TrimSpace(text), nil
}

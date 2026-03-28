package agents

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	anthropic "github.com/anthropics/anthropic-sdk-go"
	"github.com/anthropics/anthropic-sdk-go/option"
	"github.com/tsurai/agentic-framework/internal/cursor"
)

type Provider string

const (
	ProviderAnthropic    Provider = "anthropic"
	ProviderOpenAICompat Provider = "openai"
	ProviderCursor       Provider = "cursor"
	ProviderOllama       Provider = "ollama"
)

type Config struct {
	Name     string
	Model    string
	System   string
	Provider Provider
	BaseURL  string
	APIKey   string
}

type Agent struct {
	cfg        Config
	anthropic  anthropic.Client
	httpClient *http.Client
}

func New(cfg Config) *Agent {
	a := &Agent{
		cfg:        cfg,
		httpClient: &http.Client{Timeout: 10 * time.Minute},
	}
	if cfg.Provider == ProviderAnthropic || cfg.Provider == "" {
		opts := []option.RequestOption{option.WithMaxRetries(3)}
		if cfg.APIKey != "" {
			opts = append(opts, option.WithAPIKey(cfg.APIKey))
		}
		a.anthropic = anthropic.NewClient(opts...)
	}
	return a
}

func (a *Agent) Complete(ctx context.Context, prompt string) (string, error) {
	switch a.cfg.Provider {
	case ProviderCursor:
		return a.completeCursor(ctx, prompt)
	case ProviderOpenAICompat, ProviderOllama:
		return a.completeOpenAI(ctx, prompt, a.cfg.BaseURL, a.cfg.APIKey)
	default:
		return a.completeAnthropic(ctx, prompt)
	}
}

func (a *Agent) completeAnthropic(ctx context.Context, prompt string) (string, error) {
	params := anthropic.MessageNewParams{
		Model:     a.cfg.Model,
		MaxTokens: 8192,
		Messages: []anthropic.MessageParam{
			anthropic.NewUserMessage(anthropic.NewTextBlock(prompt)),
		},
	}
	if a.cfg.System != "" {
		params.System = []anthropic.TextBlockParam{
			{Type: "text", Text: a.cfg.System},
		}
	}

	msg, err := a.anthropic.Messages.New(ctx, params)
	if err != nil {
		return "", fmt.Errorf("agent %q: %w", a.cfg.Name, err)
	}

	var sb strings.Builder
	for _, block := range msg.Content {
		if block.Type == "text" {
			sb.WriteString(block.Text)
		}
	}
	return sb.String(), nil
}

func (a *Agent) completeCursor(ctx context.Context, prompt string) (string, error) {
	token := a.cfg.APIKey
	if token == "" {
		var err error
		token, err = cursor.AccessToken()
		if err != nil {
			return "", fmt.Errorf("agent %q: cursor auth: %w", a.cfg.Name, err)
		}
	}

	baseURL := a.cfg.BaseURL
	if baseURL == "" {
		baseURL = cursor.DefaultBaseURL()
	}

	return a.completeOpenAI(ctx, prompt, baseURL, token)
}

type openAIRequest struct {
	Model    string          `json:"model"`
	Messages []openAIMessage `json:"messages"`
}

type openAIMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type openAIResponse struct {
	Choices []struct {
		Message struct {
			Content string `json:"content"`
		} `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error"`
}

func (a *Agent) completeOpenAI(ctx context.Context, prompt, baseURL, apiKey string) (string, error) {
	baseURL = strings.TrimRight(baseURL, "/")
	if baseURL == "" {
		baseURL = "http://localhost:11434/v1"
	}
	// Normalise: strip trailing /v1 so we always append /v1/chat/completions once.
	baseURL = strings.TrimSuffix(baseURL, "/v1")

	messages := []openAIMessage{}
	if a.cfg.System != "" {
		messages = append(messages, openAIMessage{Role: "system", Content: a.cfg.System})
	}
	messages = append(messages, openAIMessage{Role: "user", Content: prompt})

	body, err := json.Marshal(openAIRequest{Model: a.cfg.Model, Messages: messages})
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/v1/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	if apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+apiKey)
	}

	resp, err := a.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("agent %q: %w", a.cfg.Name, err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	var result openAIResponse
	if err := json.Unmarshal(data, &result); err != nil {
		return "", fmt.Errorf("agent %q: invalid response from %s: %w", a.cfg.Name, baseURL, err)
	}
	if result.Error != nil {
		return "", fmt.Errorf("agent %q: API error: %s", a.cfg.Name, result.Error.Message)
	}
	if len(result.Choices) == 0 {
		return "", fmt.Errorf("agent %q: empty response from %s", a.cfg.Name, baseURL)
	}

	return result.Choices[0].Message.Content, nil
}

func (a *Agent) Name() string  { return a.cfg.Name }
func (a *Agent) Model() string { return a.cfg.Model }

package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Provider interface {
	Name() string
	ModelName() string
	IsEnabled() bool
	Chat(ctx context.Context, systemPrompt, userPrompt string, jsonMode bool) (string, error)
	Health(ctx context.Context) bool
}

type OllamaProvider struct {
	baseURL    string
	apiKey     string
	model      string
	timeout    time.Duration
	maxRetries int
	enabled    bool
	numGPU     *int
	client     *http.Client
}

func NewOllamaProvider(baseURL, model string, timeout time.Duration, maxRetries int, enabled bool, numGPU ...*int) *OllamaProvider {
	var gpu *int
	if len(numGPU) > 0 {
		gpu = numGPU[0]
	}
	return &OllamaProvider{
		baseURL:    strings.TrimRight(baseURL, "/"),
		model:      model,
		timeout:    timeout,
		maxRetries: maxRetries,
		enabled:    enabled,
		numGPU:     gpu,
		client:     &http.Client{Timeout: timeout},
	}
}

func (o *OllamaProvider) SetAPIKey(key string) {
	o.apiKey = strings.TrimSpace(key)
}

func truncateErrorText(s string, maxChars int) string {
	s = strings.TrimSpace(s)
	if maxChars <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) <= maxChars {
		return s
	}
	if maxChars <= 3 {
		return string(runes[:maxChars])
	}
	return string(runes[:maxChars-3]) + "..."
}

func (o *OllamaProvider) Name() string      { return "ollama" }
func (o *OllamaProvider) ModelName() string { return o.model }
func (o *OllamaProvider) IsEnabled() bool   { return o.enabled && o.baseURL != "" && o.model != "" }

type ollamaChatReq struct {
	Model    string          `json:"model"`
	Messages []ollamaMessage `json:"messages"`
	Stream   bool            `json:"stream"`
	Format   string          `json:"format,omitempty"`
	Options  map[string]any  `json:"options,omitempty"`
}

type ollamaMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type ollamaChatResp struct {
	Message ollamaMessage `json:"message"`
	Error   string        `json:"error,omitempty"`
}

func (o *OllamaProvider) Health(ctx context.Context) bool {
	if !o.IsEnabled() {
		return false
	}
	reqCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, o.baseURL+"/api/tags", nil)
	if err != nil {
		return false
	}
	if o.apiKey != "" {
		req.Header.Set("Authorization", "Bearer "+o.apiKey)
	}
	resp, err := o.client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return resp.StatusCode >= 200 && resp.StatusCode < 300
}

func (o *OllamaProvider) Chat(ctx context.Context, systemPrompt, userPrompt string, jsonMode bool) (string, error) {
	if !o.IsEnabled() {
		return "", errors.New("AI provider is disabled")
	}

	payload := ollamaChatReq{
		Model: o.model,
		Messages: []ollamaMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userPrompt},
		},
		Stream: false,
	}
	if jsonMode {
		payload.Format = "json"
	}
	if o.numGPU != nil {
		payload.Options = map[string]any{"num_gpu": *o.numGPU}
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	var lastErr error
	attempts := o.maxRetries + 1
	if attempts < 1 {
		attempts = 1
	}

	for attempt := 0; attempt < attempts; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(attempt*250) * time.Millisecond
			select {
			case <-ctx.Done():
				return "", ctx.Err()
			case <-time.After(backoff):
			}
		}

		reqCtx, cancel := context.WithTimeout(ctx, o.timeout)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, o.baseURL+"/api/chat", bytes.NewReader(bodyBytes))
		if err != nil {
			cancel()
			return "", err
		}
		req.Header.Set("Content-Type", "application/json")
		if o.apiKey != "" {
			req.Header.Set("Authorization", "Bearer "+o.apiKey)
		}

		resp, err := o.client.Do(req)
		if err != nil {
			cancel()
			lastErr = err
			continue
		}

		rawResp, readErr := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		resp.Body.Close()
		cancel()

		if readErr != nil {
			lastErr = readErr
			continue
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			lastErr = fmt.Errorf("ollama returned status %d: %s", resp.StatusCode, truncateErrorText(string(rawResp), 300))
			continue
		}

		var parsed ollamaChatResp
		if err := json.Unmarshal(rawResp, &parsed); err != nil {
			lastErr = fmt.Errorf("decode ollama response: %w", err)
			continue
		}
		if parsed.Error != "" {
			lastErr = errors.New(truncateErrorText(parsed.Error, 300))
			continue
		}
		content := strings.TrimSpace(parsed.Message.Content)
		if content == "" {
			lastErr = errors.New("empty response from ollama")
			continue
		}
		return content, nil
	}

	if lastErr == nil {
		lastErr = errors.New("ollama request failed")
	}
	return "", lastErr
}

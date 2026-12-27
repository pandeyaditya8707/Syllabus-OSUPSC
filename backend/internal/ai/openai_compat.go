package ai

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// OpenAICompatProvider supports any OpenAI-compatible Chat Completions endpoint
// such as Google Gemini (/v1beta/openai), Groq, OpenRouter, or vLLM.
type OpenAICompatProvider struct {
	providerName string
	baseURL      string
	apiKey       string
	model        string
	timeout      time.Duration
	maxRetries   int
	enabled      bool
	client       *http.Client
}

func NewOpenAICompatProvider(providerName, baseURL, apiKey, model string, timeout time.Duration, maxRetries int, enabled bool) *OpenAICompatProvider {
	if providerName == "" {
		providerName = "openai_compat"
	}
	return &OpenAICompatProvider{
		providerName: providerName,
		baseURL:      strings.TrimRight(baseURL, "/"),
		apiKey:       strings.TrimSpace(apiKey),
		model:        model,
		timeout:      timeout,
		maxRetries:   maxRetries,
		enabled:      enabled,
		client:       &http.Client{Timeout: timeout},
	}
}

func (p *OpenAICompatProvider) Name() string      { return p.providerName }
func (p *OpenAICompatProvider) ModelName() string { return p.model }
func (p *OpenAICompatProvider) IsEnabled() bool {
	return p.enabled && p.baseURL != "" && p.model != "" && p.apiKey != ""
}

type openAIChatReq struct {
	Model          string            `json:"model"`
	Messages       []ollamaMessage   `json:"messages"`
	ResponseFormat map[string]string `json:"response_format,omitempty"`
}

type openAIChatResp struct {
	Choices []struct {
		Message ollamaMessage `json:"message"`
	} `json:"choices"`
	Error *struct {
		Message string `json:"message"`
	} `json:"error,omitempty"`
}

func (p *OpenAICompatProvider) Health(ctx context.Context) bool {
	if !p.IsEnabled() {
		return false
	}
	reqCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, p.baseURL+"/models", nil)
	if err != nil {
		return false
	}
	req.Header.Set("Authorization", "Bearer "+p.apiKey)
	resp, err := p.client.Do(req)
	if err != nil {
		return false
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	return resp.StatusCode >= 200 && resp.StatusCode < 300
}

func parseRetryAfter(headerVal string) (time.Duration, bool) {
	v := strings.TrimSpace(headerVal)
	if v == "" {
		return 0, false
	}
	const maxRetryAfter = 3 * time.Second
	if secs, err := strconv.Atoi(v); err == nil {
		if secs <= 0 {
			return 0, true
		}
		d := time.Duration(secs) * time.Second
		if d > maxRetryAfter {
			d = maxRetryAfter
		}
		return d, true
	}
	if t, err := http.ParseTime(v); err == nil {
		d := time.Until(t)
		if d <= 0 {
			return 0, true
		}
		if d > maxRetryAfter {
			d = maxRetryAfter
		}
		return d, true
	}
	return 0, false
}

func (p *OpenAICompatProvider) Chat(ctx context.Context, systemPrompt, userPrompt string, jsonMode bool) (string, error) {
	if !p.IsEnabled() {
		return "", errors.New("AI provider is disabled or missing API key")
	}

	payload := openAIChatReq{
		Model: p.model,
		Messages: []ollamaMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: userPrompt},
		},
	}
	if jsonMode {
		payload.ResponseFormat = map[string]string{"type": "json_object"}
	}

	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	var lastErr error
	var nextBackoff time.Duration
	var hasCustomBackoff bool
	attempts := p.maxRetries + 1
	if attempts < 1 {
		attempts = 1
	}

	for attempt := 0; attempt < attempts; attempt++ {
		if attempt > 0 {
			backoff := time.Duration(attempt*300) * time.Millisecond
			if hasCustomBackoff {
				backoff = nextBackoff
			}
			nextBackoff = 0
			hasCustomBackoff = false
			if backoff > 0 {
				select {
				case <-ctx.Done():
					return "", ctx.Err()
				case <-time.After(backoff):
				}
			} else if ctx.Err() != nil {
				return "", ctx.Err()
			}
		}

		reqCtx, cancel := context.WithTimeout(ctx, p.timeout)
		req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, p.baseURL+"/chat/completions", bytes.NewReader(bodyBytes))
		if err != nil {
			cancel()
			return "", err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+p.apiKey)

		resp, err := p.client.Do(req)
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
			lastErr = fmt.Errorf("%s returned status %d: %s", p.providerName, resp.StatusCode, truncateErrorText(string(rawResp), 300))
			// Do not retry auth/quota/not-found client errors
			if resp.StatusCode == 400 || resp.StatusCode == 401 || resp.StatusCode == 402 || resp.StatusCode == 403 || resp.StatusCode == 404 {
				return "", lastErr
			}
			if resp.StatusCode == http.StatusTooManyRequests {
				if ra, ok := parseRetryAfter(resp.Header.Get("Retry-After")); ok {
					nextBackoff = ra
					hasCustomBackoff = true
				}
			}
			continue
		}

		var parsed openAIChatResp
		if err := json.Unmarshal(rawResp, &parsed); err != nil {
			lastErr = fmt.Errorf("decode %s response: %w", p.providerName, err)
			continue
		}
		if parsed.Error != nil && parsed.Error.Message != "" {
			lastErr = errors.New(truncateErrorText(parsed.Error.Message, 300))
			continue
		}
		if len(parsed.Choices) == 0 {
			lastErr = fmt.Errorf("empty choices from %s", p.providerName)
			continue
		}
		content := strings.TrimSpace(parsed.Choices[0].Message.Content)
		// Strip accidental markdown code fences in JSON mode
		if jsonMode && strings.HasPrefix(content, "```") {
			content = strings.TrimPrefix(content, "```json")
			content = strings.TrimPrefix(content, "```")
			content = strings.TrimSuffix(content, "```")
			content = strings.TrimSpace(content)
		}
		if content == "" {
			lastErr = fmt.Errorf("empty response from %s", p.providerName)
			continue
		}
		return content, nil
	}

	if lastErr == nil {
		lastErr = fmt.Errorf("%s request failed", p.providerName)
	}
	return "", lastErr
}

package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"
)

const openAIDefaultBase = "https://api.openai.com/v1"

// OpenAI calls any OpenAI-compatible chat completions API (OpenAI, Mistral, a self-hosted gateway...).
// The model is required: there is no sensible default across vendors.
type OpenAI struct {
	cfg  ProviderConfig
	http *http.Client
}

func NewOpenAI(cfg ProviderConfig) *OpenAI {
	if cfg.BaseURL == "" {
		cfg.BaseURL = openAIDefaultBase
	}
	return &OpenAI{cfg: cfg, http: &http.Client{Timeout: 60 * time.Second}}
}

func (o *OpenAI) Name() string { return "openai" }

func (o *OpenAI) Complete(ctx context.Context, system, prompt string) (string, error) {
	if o.cfg.Model == "" {
		return "", errors.New("model not configured")
	}
	body, _ := json.Marshal(map[string]any{
		"model": o.cfg.Model,
		"messages": []map[string]string{
			{"role": "system", "content": system},
			{"role": "user", "content": prompt},
		},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(o.cfg.BaseURL, "/")+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+o.cfg.APIKey)
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := doJSON(o.http, req, &out); err != nil {
		return "", err
	}
	if len(out.Choices) == 0 || out.Choices[0].Message.Content == "" {
		return "", errors.New("empty completion")
	}
	return out.Choices[0].Message.Content, nil
}

func (o *OpenAI) Embed(context.Context, string) ([]float32, error) {
	return nil, ErrNotSupported
}

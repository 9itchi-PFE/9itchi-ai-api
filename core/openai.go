package core

import (
	"bytes"
	"context"
	"encoding/base64"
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
	name string // the provider name its keys rotate and its usage is reported under
	cfg  ProviderConfig
	http *http.Client
}

func NewOpenAI(cfg ProviderConfig) *OpenAI {
	if cfg.BaseURL == "" {
		cfg.BaseURL = openAIDefaultBase
	}
	return newOpenAICompatible("openai", cfg)
}

func newOpenAICompatible(name string, cfg ProviderConfig) *OpenAI {
	return &OpenAI{name: name, cfg: cfg, http: &http.Client{Timeout: 60 * time.Second}}
}

func (o *OpenAI) Name() string { return o.name }

func (o *OpenAI) Complete(ctx context.Context, system, prompt string) (string, error) {
	return o.send(ctx, system, prompt)
}

// CompleteImage sends the image as a data URL part of the user message.
func (o *OpenAI) CompleteImage(ctx context.Context, system, prompt string, img Image) (string, error) {
	url := "data:" + img.MediaType + ";base64," + base64.StdEncoding.EncodeToString(img.Data)
	return o.send(ctx, system, []map[string]any{
		{"type": "text", "text": prompt},
		{"type": "image_url", "image_url": map[string]string{"url": url}},
	})
}

func (o *OpenAI) send(ctx context.Context, system string, content any) (string, error) {
	keys := o.cfg.keys()
	if len(keys) == 0 {
		return "", ErrNoKey
	}
	if o.cfg.Model == "" {
		return "", errors.New("model not configured")
	}
	payload := map[string]any{
		"model": o.cfg.Model,
		"messages": []map[string]any{
			{"role": "system", "content": system},
			{"role": "user", "content": content},
		},
	}
	if o.cfg.JSONMode {
		payload["response_format"] = map[string]string{"type": "json_object"}
	}
	if o.cfg.ReasoningEffort != "" {
		payload["reasoning_effort"] = o.cfg.ReasoningEffort
	}
	body, _ := json.Marshal(payload)
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
		Usage struct {
			TotalTokens int64 `json:"total_tokens"`
		} `json:"usage"`
	}
	key, err := withKeys(o.name, keys, func(apiKey string) error {
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(o.cfg.BaseURL, "/")+"/chat/completions", bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Authorization", "Bearer "+apiKey)
		return doJSON(o.http, req, &out)
	})
	if err != nil {
		return "", err
	}
	o.cfg.report(out.Usage.TotalTokens, key)
	if len(out.Choices) == 0 || out.Choices[0].Message.Content == "" {
		return "", errors.New("empty completion")
	}
	return out.Choices[0].Message.Content, nil
}

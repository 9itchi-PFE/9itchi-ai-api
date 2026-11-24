package core

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

const (
	anthropicDefaultBase  = "https://api.anthropic.com"
	anthropicDefaultModel = "claude-sonnet-5-5"
	anthropicVersion      = "2023-06-01"
	maxResponseBytes      = 4 << 20
	defaultMaxTokens      = 4096
)

// Anthropic calls the Claude Messages API.
type Anthropic struct {
	cfg  ProviderConfig
	http *http.Client
}

func NewAnthropic(cfg ProviderConfig) *Anthropic {
	if cfg.BaseURL == "" {
		cfg.BaseURL = anthropicDefaultBase
	}
	if cfg.Model == "" {
		cfg.Model = anthropicDefaultModel
	}
	return &Anthropic{cfg: cfg, http: &http.Client{Timeout: 60 * time.Second}}
}

func (a *Anthropic) Name() string { return "anthropic" }

func (a *Anthropic) Complete(ctx context.Context, system, prompt string) (string, error) {
	return a.send(ctx, system, prompt)
}

// CompleteImage sends the image as a base64 content block before the prompt.
func (a *Anthropic) CompleteImage(ctx context.Context, system, prompt string, img Image) (string, error) {
	return a.send(ctx, system, []map[string]any{
		{"type": "image", "source": map[string]string{"type": "base64", "media_type": img.MediaType, "data": base64.StdEncoding.EncodeToString(img.Data)}},
		{"type": "text", "text": prompt},
	})
}

func (a *Anthropic) send(ctx context.Context, system string, content any) (string, error) {
	body, _ := json.Marshal(map[string]any{
		"model":      a.cfg.Model,
		"max_tokens": defaultMaxTokens,
		"system":     system,
		"messages":   []map[string]any{{"role": "user", "content": content}},
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(a.cfg.BaseURL, "/")+"/v1/messages", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-api-key", a.cfg.APIKey)
	req.Header.Set("anthropic-version", anthropicVersion)
	var out struct {
		Content []struct {
			Type string `json:"type"`
			Text string `json:"text"`
		} `json:"content"`
	}
	if err := doJSON(a.http, req, &out); err != nil {
		return "", err
	}
	var sb strings.Builder
	for _, c := range out.Content {
		if c.Type == "text" {
			sb.WriteString(c.Text)
		}
	}
	if sb.Len() == 0 {
		return "", errors.New("empty completion")
	}
	return sb.String(), nil
}

func (a *Anthropic) Embed(context.Context, string) ([]float32, error) {
	return nil, ErrNotSupported
}

// doJSON sends req and decodes a 2xx JSON body into out. Error bodies are never echoed (they may quote the prompt).
func doJSON(client *http.Client, req *http.Request, out any) error {
	resp, err := client.Do(req)
	if err != nil {
		return errors.New("request failed")
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxResponseBytes))
		return fmt.Errorf("status %d", resp.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes)).Decode(out); err != nil {
		return errors.New("decode failed")
	}
	return nil
}

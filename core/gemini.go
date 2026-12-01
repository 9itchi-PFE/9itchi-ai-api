package core

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	geminiDefaultBase  = "https://generativelanguage.googleapis.com/v1beta"
	geminiDefaultModel = "gemini-flash-latest"
)

// Gemini calls the Google Gemini generateContent API.
type Gemini struct {
	cfg  ProviderConfig
	http *http.Client
}

func NewGemini(cfg ProviderConfig) *Gemini {
	if cfg.BaseURL == "" {
		cfg.BaseURL = geminiDefaultBase
	}
	if cfg.Model == "" {
		cfg.Model = geminiDefaultModel
	}
	return &Gemini{cfg: cfg, http: &http.Client{Timeout: 60 * time.Second}}
}

func (g *Gemini) Name() string { return "gemini" }

func (g *Gemini) Complete(ctx context.Context, system, prompt string) (string, error) {
	return g.send(ctx, system, []map[string]any{{"text": prompt}})
}

// CompleteImage sends the image as an inline data part before the prompt.
func (g *Gemini) CompleteImage(ctx context.Context, system, prompt string, img Image) (string, error) {
	return g.send(ctx, system, []map[string]any{
		{"inlineData": map[string]string{"mimeType": img.MediaType, "data": base64.StdEncoding.EncodeToString(img.Data)}},
		{"text": prompt},
	})
}

func (g *Gemini) send(ctx context.Context, system string, parts []map[string]any) (string, error) {
	keys := g.cfg.keys()
	if len(keys) == 0 {
		return "", ErrNoKey
	}
	body, _ := json.Marshal(map[string]any{
		"systemInstruction": map[string]any{"parts": []map[string]any{{"text": system}}},
		"contents":          []map[string]any{{"role": "user", "parts": parts}},
		// Every prompt asks for JSON; minimal thinking keeps latency low (thinkingBudget 0 is rejected by Gemini 3 models).
		"generationConfig": map[string]any{
			"responseMimeType": "application/json",
			"thinkingConfig":   map[string]any{"thinkingLevel": "minimal"},
		},
	})
	endpoint := strings.TrimRight(g.cfg.BaseURL, "/") + "/models/" + url.PathEscape(g.cfg.Model) + ":generateContent"
	var out struct {
		Candidates []struct {
			Content struct {
				Parts []struct {
					Text string `json:"text"`
				} `json:"parts"`
			} `json:"content"`
		} `json:"candidates"`
		UsageMetadata struct {
			TotalTokenCount int64 `json:"totalTokenCount"`
		} `json:"usageMetadata"`
	}
	// Gemini answers 503 during demand spikes; retry a few times with a growing pause. A refused key gives way to
	// the next one.
	key, err := withKeys("gemini", keys, func(apiKey string) error {
		var err error
		for attempt := 0; attempt < 4; attempt++ {
			var req *http.Request
			req, err = http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
			if err != nil {
				return err
			}
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("x-goog-api-key", apiKey)
			if err = doJSON(g.http, req, &out); err == nil || err.Error() != "status 503" {
				break
			}
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(attempt+1) * 2 * time.Second):
			}
		}
		return err
	})
	if err != nil {
		return "", err
	}
	g.cfg.report(out.UsageMetadata.TotalTokenCount, key)
	var sb strings.Builder
	if len(out.Candidates) > 0 {
		for _, p := range out.Candidates[0].Content.Parts {
			sb.WriteString(p.Text)
		}
	}
	if sb.Len() == 0 {
		return "", errors.New("empty completion")
	}
	return sb.String(), nil
}

func (g *Gemini) Embed(context.Context, string) ([]float32, error) {
	return nil, ErrNotSupported
}

package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const llamaDefaultBase = "https://api.cloud.llamaindex.ai"

// LlamaExtract reads a CV file (text or picture) with LlamaIndex's LlamaCloud Extract and returns the JSON
// object described by a schema. It replaces the chat model for CV parsing.
type LlamaExtract struct {
	apiKey string
	base   string
	tier   string
	http   *http.Client
	poll   time.Duration
	// key overrides apiKey when it returns a value (the token an admin set; both may be a comma separated list);
	// usage receives one per extraction and the key it used.
	key   func() string
	usage func(n int64, key string)
}

// WithTracking lets an admin-set token override the env key and reports each extraction to the credit tracker.
func (l *LlamaExtract) WithTracking(key func() string, usage func(n int64, key string)) *LlamaExtract {
	l.key, l.usage = key, usage
	return l
}

func (l *LlamaExtract) keys() []string { return pickKeys(l.key, l.apiKey) }

func (l *LlamaExtract) report(amount int64, key string) {
	if l.usage != nil {
		l.usage(amount, key)
	}
}

// NewLlamaExtract builds the extractor. Never log apiKey.
func NewLlamaExtract(apiKey, baseURL, tier string) *LlamaExtract {
	if baseURL == "" {
		baseURL = llamaDefaultBase
	}
	if tier == "" {
		tier = "cost_effective"
	}
	return &LlamaExtract{apiKey: apiKey, base: strings.TrimRight(baseURL, "/"), tier: tier,
		http: &http.Client{Timeout: 60 * time.Second}, poll: time.Second}
}

// Extract uploads the file, runs the extraction and waits for the result (at most 70 s, so the caller's fallback
// to the LLM chain still fits in resume-api's two-minute reading budget). Keys rotate only until the job exists (a
// refused upload or start costs nothing); from then on that key owns the job and its credit, which is reported even
// when the wait fails.
func (l *LlamaExtract) Extract(ctx context.Context, filename string, data []byte, schema map[string]any, system string) (string, error) {
	var jobID string
	key, err := withKeys("llamaindex", l.keys(), func(key string) error {
		fileID, err := l.upload(ctx, key, filename, data)
		if err != nil {
			return err
		}
		jobID, err = l.start(ctx, key, fileID, schema, system)
		return err
	})
	if err != nil {
		return "", err
	}
	l.report(1, key)
	return l.wait(ctx, key, jobID)
}

// start creates the extraction job for an uploaded file.
func (l *LlamaExtract) start(ctx context.Context, key, fileID string, schema map[string]any, system string) (string, error) {
	body, _ := json.Marshal(map[string]any{
		"file_input": fileID,
		"configuration": map[string]any{
			"data_schema":       schema,
			"extraction_target": "per_doc",
			"tier":              l.tier,
			"system_prompt":     system,
		},
	})
	var job struct {
		ID string `json:"id"`
	}
	if err := l.do(ctx, key, http.MethodPost, "/api/v2/extract", "application/json", bytes.NewReader(body), &job); err != nil {
		return "", err
	}
	if job.ID == "" {
		return "", errors.New("no job id")
	}
	return job.ID, nil
}

// wait polls the job with the key that created it until it ends, at most 70 s.
func (l *LlamaExtract) wait(ctx context.Context, key, jobID string) (string, error) {
	deadline := time.Now().Add(70 * time.Second)
	for time.Now().Before(deadline) {
		var st struct {
			Status        string          `json:"status"`
			ExtractResult json.RawMessage `json:"extract_result"`
		}
		if err := l.do(ctx, key, http.MethodGet, "/api/v2/extract/"+url.PathEscape(jobID), "", nil, &st); err != nil {
			return "", err
		}
		switch strings.ToUpper(st.Status) {
		case "COMPLETED":
			if len(st.ExtractResult) == 0 || string(st.ExtractResult) == "null" {
				return "", errors.New("empty extraction")
			}
			return string(st.ExtractResult), nil
		case "FAILED", "CANCELLED":
			return "", fmt.Errorf("extraction %s", strings.ToLower(st.Status))
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(l.poll):
		}
	}
	return "", errors.New("extraction timed out")
}

func (l *LlamaExtract) upload(ctx context.Context, key, filename string, data []byte) (string, error) {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	part, err := w.CreateFormFile("file", filename)
	if err != nil {
		return "", err
	}
	if _, err := part.Write(data); err != nil {
		return "", err
	}
	_ = w.WriteField("purpose", "extract")
	if err := w.Close(); err != nil {
		return "", err
	}
	var out struct {
		ID string `json:"id"`
	}
	if err := l.do(ctx, key, http.MethodPost, "/api/v1/beta/files", w.FormDataContentType(), &buf, &out); err != nil {
		return "", err
	}
	if out.ID == "" {
		return "", errors.New("no file id")
	}
	return out.ID, nil
}

func (l *LlamaExtract) do(ctx context.Context, key, method, path, contentType string, body io.Reader, out any) error {
	req, err := http.NewRequestWithContext(ctx, method, l.base+path, body)
	if err != nil {
		return err
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	req.Header.Set("Authorization", "Bearer "+key)
	return doJSON(l.http, req, out)
}

package core

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeProvider struct {
	name string
	out  string
	err  error
	hits int
}

func (f *fakeProvider) Name() string { return f.name }
func (f *fakeProvider) Complete(context.Context, string, string) (string, error) {
	f.hits++
	return f.out, f.err
}

func TestChainFallsBack(t *testing.T) {
	a := &fakeProvider{name: "a", err: errors.New("down")}
	b := &fakeProvider{name: "b", out: "ok"}
	c := &fakeProvider{name: "c", out: "never"}
	out, err := Chain{Providers: []LLMProvider{a, b, c}}.Complete(context.Background(), "s", "p")
	require.NoError(t, err)
	assert.Equal(t, "ok", out)
	assert.Equal(t, 0, c.hits, "stops at the first success")

	_, err = Chain{Providers: []LLMProvider{a}}.Complete(context.Background(), "s", "p")
	assert.EqualError(t, err, "all AI providers failed: a: down")

	_, err = Chain{}.Complete(context.Background(), "s", "p")
	assert.ErrorIs(t, err, ErrNoProvider)

	_, err = Chain{Providers: []LLMProvider{a}}.Embed(context.Background(), "x")
	assert.ErrorIs(t, err, ErrNotSupported, "no provider embeds")
}

func TestGeminiComplete(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/models/m:generateContent", r.URL.Path)
		assert.Equal(t, "k", r.Header.Get("x-goog-api-key"))
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		sys := body["systemInstruction"].(map[string]any)["parts"].([]any)[0].(map[string]any)
		assert.Equal(t, "sys", sys["text"])
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"hello "},{"text":"world"}]}}]}`))
	}))
	defer srv.Close()
	out, err := NewGemini(ProviderConfig{APIKey: "k", Model: "m", BaseURL: srv.URL}).Complete(context.Background(), "sys", "hi")
	require.NoError(t, err)
	assert.Equal(t, "hello world", out)
}

func TestProviderErrorsHideBodies(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":"the prompt said: secret cv text"}`))
	}))
	defer srv.Close()
	_, err := NewGemini(ProviderConfig{APIKey: "k", BaseURL: srv.URL}).Complete(context.Background(), "s", "p")
	assert.EqualError(t, err, "status 429")
	_, err = NewOpenAI(ProviderConfig{APIKey: "k", Model: "m", BaseURL: srv.URL}).Complete(context.Background(), "s", "p")
	assert.EqualError(t, err, "status 429")
}

func TestOpenAIComplete(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/chat/completions", r.URL.Path)
		assert.Equal(t, "Bearer k", r.Header.Get("Authorization"))
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}]}`))
	}))
	defer srv.Close()
	out, err := NewOpenAI(ProviderConfig{APIKey: "k", Model: "m", BaseURL: srv.URL}).Complete(context.Background(), "s", "p")
	require.NoError(t, err)
	assert.Equal(t, "ok", out)

	_, err = NewOpenAI(ProviderConfig{APIKey: "k", BaseURL: srv.URL}).Complete(context.Background(), "s", "p")
	assert.EqualError(t, err, "model not configured")
}

type visionProvider struct {
	fakeProvider
	img Image
}

func (v *visionProvider) CompleteImage(_ context.Context, _, _ string, img Image) (string, error) {
	v.hits++
	v.img = img
	return v.out, v.err
}

func TestChainCompleteImageSkipsTextOnlyProviders(t *testing.T) {
	text := &fakeProvider{name: "text", out: "no"}
	down := &visionProvider{fakeProvider: fakeProvider{name: "down", err: errors.New("down")}}
	ok := &visionProvider{fakeProvider: fakeProvider{name: "ok", out: "read"}}
	out, err := Chain{Providers: []LLMProvider{text, down, ok}}.CompleteImage(context.Background(), "s", "p", Image{MediaType: "image/png", Data: []byte{1}})
	require.NoError(t, err)
	assert.Equal(t, "read", out)
	assert.Equal(t, 0, text.hits)
	assert.Equal(t, []byte{1}, ok.img.Data)

	_, err = Chain{Providers: []LLMProvider{text}}.CompleteImage(context.Background(), "s", "p", Image{})
	assert.ErrorIs(t, err, ErrNotSupported)
	_, err = Chain{}.CompleteImage(context.Background(), "s", "p", Image{})
	assert.ErrorIs(t, err, ErrNoProvider)
}

func TestGeminiAndOpenAISendTheImage(t *testing.T) {
	var geminiBody, openaiBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b := new(strings.Builder)
		_, _ = io.Copy(b, r.Body)
		if strings.HasSuffix(r.URL.Path, ":generateContent") {
			geminiBody = b.String()
			_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"ok"}]}}]}`))
			return
		}
		openaiBody = b.String()
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}]}`))
	}))
	defer srv.Close()
	img := Image{MediaType: "image/jpeg", Data: []byte{1, 2, 3}}
	out, err := NewGemini(ProviderConfig{APIKey: "k", Model: "m", BaseURL: srv.URL}).CompleteImage(context.Background(), "s", "read", img)
	require.NoError(t, err)
	assert.Equal(t, "ok", out)
	assert.Contains(t, geminiBody, `"inlineData":{"data":"AQID","mimeType":"image/jpeg"}`)
	assert.Contains(t, geminiBody, `"text":"read"`)

	_, err = NewOpenAI(ProviderConfig{APIKey: "k", Model: "m", BaseURL: srv.URL}).CompleteImage(context.Background(), "s", "read", img)
	require.NoError(t, err)
	assert.Contains(t, openaiBody, `"url":"data:image/jpeg;base64,AQID"`)
}

func TestDefaultProvidersKnowsAll(t *testing.T) {
	f := DefaultProviders()
	assert.Equal(t, "gemini", f["gemini"](ProviderConfig{}).Name())
	assert.Equal(t, "openai", f["openai"](ProviderConfig{}).Name())
	assert.Equal(t, "groq", f["groq"](ProviderConfig{}).Name())
}

func TestGroqDefaultsJSONModeAndReasoningEffort(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/chat/completions", r.URL.Path)
		assert.Equal(t, "Bearer gk", r.Header.Get("Authorization"))
		body = map[string]any{}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"ok\":true}"}}],"usage":{"total_tokens":42}}`))
	}))
	defer srv.Close()
	var used int64
	var usedKey string
	g := NewGroq(ProviderConfig{APIKey: "gk", BaseURL: srv.URL, Usage: func(n int64, k string) { used, usedKey = n, k }})
	out, err := g.Complete(context.Background(), "s", "p")
	require.NoError(t, err)
	assert.Equal(t, `{"ok":true}`, out)
	assert.Equal(t, "openai/gpt-oss-120b", body["model"])
	assert.Equal(t, map[string]any{"type": "json_object"}, body["response_format"])
	assert.Equal(t, "low", body["reasoning_effort"])
	assert.Equal(t, int64(42), used, "usage is reported for the credit tracker")
	assert.Equal(t, "gk", usedKey)

	_, err = NewGroq(ProviderConfig{APIKey: "gk", BaseURL: srv.URL, Model: "llama-3.3-70b-versatile", ReasoningEffort: "off"}).
		Complete(context.Background(), "s", "p")
	require.NoError(t, err)
	assert.Equal(t, "llama-3.3-70b-versatile", body["model"])
	assert.NotContains(t, body, "reasoning_effort", `"off" sends no effort`)

	_, isVision := any(g).(VisionProvider)
	assert.False(t, isVision, "gpt-oss reads text only: photos go to the next provider")

	_, err = NewGroq(ProviderConfig{BaseURL: srv.URL}).Complete(context.Background(), "s", "p")
	assert.ErrorIs(t, err, ErrNoKey)
}

func TestOpenAIOmitsGroqOnlyOptions(t *testing.T) {
	var body map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body = map[string]any{}
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"ok"}}]}`))
	}))
	defer srv.Close()
	_, err := NewOpenAI(ProviderConfig{APIKey: "k", Model: "m", BaseURL: srv.URL}).Complete(context.Background(), "s", "p")
	require.NoError(t, err)
	assert.NotContains(t, body, "response_format")
	assert.NotContains(t, body, "reasoning_effort")
}

func TestProviderUsesAdminKeyAndReportsTokens(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-goog-api-key") != "admin-key" {
			w.WriteHeader(http.StatusUnauthorized) // the env key is refused here: the pool moves on to the admin key
			return
		}
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"hi"}]}}],"usageMetadata":{"totalTokenCount":42}}`))
	}))
	defer srv.Close()
	var used int64
	cfg := ProviderConfig{APIKey: "env-key", Model: "m", BaseURL: srv.URL,
		Key: func() string { return "admin-key" }, Usage: func(n int64, key string) { used += n; assert.Equal(t, "admin-key", key) }}
	_, err := NewGemini(cfg).Complete(context.Background(), "s", "p")
	require.NoError(t, err)
	assert.Equal(t, int64(42), used)
}

func TestKeylessProviderIsSkippedNotFailed(t *testing.T) {
	keyless := NewGemini(ProviderConfig{Model: "m"})
	_, err := keyless.Complete(context.Background(), "s", "p")
	assert.ErrorIs(t, err, ErrNoKey)

	good := &fakeProvider{name: "b", out: "ok"}
	out, err := Chain{Providers: []LLMProvider{keyless, good}}.Complete(context.Background(), "s", "p")
	require.NoError(t, err)
	assert.Equal(t, "ok", out)

	_, err = Chain{Providers: []LLMProvider{keyless}}.Complete(context.Background(), "s", "p")
	assert.ErrorIs(t, err, ErrNoProvider, "only keyless providers still answers 503")
}

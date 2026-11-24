package core

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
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
func (f *fakeProvider) Embed(context.Context, string) ([]float32, error) { return nil, ErrNotSupported }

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
	assert.Error(t, err)
}

func TestAnthropicComplete(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, "/v1/messages", r.URL.Path)
		assert.Equal(t, "k", r.Header.Get("x-api-key"))
		assert.Equal(t, anthropicVersion, r.Header.Get("anthropic-version"))
		var body map[string]any
		require.NoError(t, json.NewDecoder(r.Body).Decode(&body))
		assert.Equal(t, "m", body["model"])
		assert.Equal(t, "sys", body["system"])
		_, _ = w.Write([]byte(`{"content":[{"type":"text","text":"hello "},{"type":"text","text":"world"}]}`))
	}))
	defer srv.Close()
	out, err := NewAnthropic(ProviderConfig{APIKey: "k", Model: "m", BaseURL: srv.URL}).Complete(context.Background(), "sys", "hi")
	require.NoError(t, err)
	assert.Equal(t, "hello world", out)
}

func TestProviderErrorsHideBodies(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
		_, _ = w.Write([]byte(`{"error":"the prompt said: secret cv text"}`))
	}))
	defer srv.Close()
	_, err := NewAnthropic(ProviderConfig{APIKey: "k", BaseURL: srv.URL}).Complete(context.Background(), "s", "p")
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

func TestDefaultProvidersKnowsBoth(t *testing.T) {
	f := DefaultProviders()
	assert.Equal(t, "anthropic", f["anthropic"](ProviderConfig{}).Name())
	assert.Equal(t, "openai", f["openai"](ProviderConfig{}).Name())
}

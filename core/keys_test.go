package core

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSplitAndPickKeys(t *testing.T) {
	assert.Equal(t, []string{"a", "b"}, splitKeys(" a, ,b,a "))
	assert.Empty(t, splitKeys(""))
	assert.Equal(t, []string{"x", "y", "a"}, pickKeys(func() string { return "x,y" }, "a"), "admin and env keys pooled")
	assert.Equal(t, []string{"a", "x"}, pickKeys(func() string { return "a,x" }, "a"), "a key in both counts once")
	assert.Equal(t, []string{"a", "b"}, pickKeys(func() string { return "" }, "a,b"), "no admin key: the env ones")
	assert.Equal(t, []string{"a"}, pickKeys(nil, "a"))
}

func TestKeyRingTakesTurnsAndRestsRefusedKeys(t *testing.T) {
	r := &keyRing{resting: map[string]time.Time{}}
	now := time.Now()
	keys := []string{"a", "b", "c"}
	assert.Equal(t, []string{"a", "b", "c"}, r.order(keys, now))
	assert.Equal(t, []string{"b", "c", "a"}, r.order(keys, now))
	r.rest("c", now.Add(time.Hour))
	assert.Equal(t, []string{"a", "b", "c"}, r.order(keys, now), "a resting key comes last")
	assert.Equal(t, []string{"a", "b", "c"}, r.order(keys, now.Add(2*time.Hour)), "rested: back in turn")
}

func TestWithKeysFallsBackOnRefusedKeysOnly(t *testing.T) {
	_, err := withKeys("test-none", nil, func(string) error { return nil })
	assert.ErrorIs(t, err, ErrNoKey)

	var tried []string
	call := func(k string) error {
		tried = append(tried, k)
		if k == "spent" {
			return errors.New("status 429")
		}
		return nil
	}
	key, err := withKeys("test-refused", []string{"spent", "good"}, call)
	require.NoError(t, err)
	assert.Equal(t, "good", key)
	tried = nil
	key, err = withKeys("test-refused", []string{"spent", "good"}, call)
	require.NoError(t, err)
	assert.Equal(t, "good", key)
	assert.Equal(t, []string{"good"}, tried, "the refused key rests, the next call skips it")

	tried = nil
	_, err = withKeys("test-down", []string{"a", "b"}, func(k string) error {
		tried = append(tried, k)
		return errors.New("status 500")
	})
	assert.EqualError(t, err, "status 500")
	assert.Len(t, tried, 1, "an error that is not the key's tries no other key")
}

func TestGeminiTakesTheNextAdminKeyAndReportsIt(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("x-goog-api-key") != "good-key" {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		_, _ = w.Write([]byte(`{"candidates":[{"content":{"parts":[{"text":"hi"}]}}],"usageMetadata":{"totalTokenCount":7}}`))
	}))
	defer srv.Close()
	used := map[string]int64{}
	cfg := ProviderConfig{APIKey: "env-key", Model: "m", BaseURL: srv.URL,
		Key: func() string { return "bad-key, good-key" }, Usage: func(n int64, key string) { used[key] += n }}
	for range 2 {
		out, err := NewGemini(cfg).Complete(context.Background(), "s", "p")
		require.NoError(t, err)
		assert.Equal(t, "hi", out)
	}
	assert.Equal(t, map[string]int64{"good-key": 14}, used)
}

func TestLlamaExtractUsesOneKeyPerExtraction(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		seen = append(seen, auth)
		if auth != "good" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/api/v1/beta/files":
			_, _ = w.Write([]byte(`{"id":"f1"}`))
		case "/api/v2/extract":
			_, _ = w.Write([]byte(`{"id":"j1"}`))
		default:
			_, _ = w.Write([]byte(`{"status":"COMPLETED","extract_result":{"name":"x"}}`))
		}
	}))
	defer srv.Close()
	var reported []string
	l := NewLlamaExtract("bad,good", srv.URL, "").WithTracking(nil, func(n int64, key string) {
		reported = append(reported, key)
	})
	out, err := l.Extract(context.Background(), "cv.pdf", []byte("x"), map[string]any{}, "s")
	require.NoError(t, err)
	assert.JSONEq(t, `{"name":"x"}`, out)
	assert.Equal(t, []string{"good"}, reported)
	assert.Equal(t, []string{"good", "good", "good"}, seen[len(seen)-3:], "upload, run and poll with the same key")

	_, err = NewLlamaExtract("", srv.URL, "").Extract(context.Background(), "cv.pdf", nil, nil, "s")
	assert.ErrorIs(t, err, ErrNoKey)
}

func TestLlamaExtractKeepsTheJobKeyOnceTheJobExists(t *testing.T) {
	var seen []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		seen = append(seen, auth)
		switch r.URL.Path {
		case "/api/v1/beta/files":
			_, _ = w.Write([]byte(`{"id":"f1"}`))
		case "/api/v2/extract":
			_, _ = w.Write([]byte(`{"id":"j1"}`))
		default:
			w.WriteHeader(http.StatusTooManyRequests)
		}
	}))
	defer srv.Close()
	var reported []string
	l := NewLlamaExtract("first-key,second-key", srv.URL, "").WithTracking(nil, func(n int64, key string) {
		reported = append(reported, key)
	})
	_, err := l.Extract(context.Background(), "cv.pdf", []byte("x"), map[string]any{}, "s")
	require.Error(t, err)
	require.Len(t, reported, 1, "the job's credit is reported once, even when the wait fails")
	assert.Len(t, seen, 3, "a refused poll does not start the extraction again with another key")
	assert.Equal(t, []string{reported[0], reported[0], reported[0]}, seen)
}

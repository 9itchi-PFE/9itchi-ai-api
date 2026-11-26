package router

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"9itchi-ai-api/services"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
)

// A student's own token no longer opens the rewrite and the letter: they are counted against the plan by
// resume-api and email-api, which call them with the internal key.
func TestRewriteAndDraftAreInternal(t *testing.T) {
	t.Setenv("ITCHI_SECRET_KEY", strings.Repeat("s", 32))
	t.Setenv("ITCHI_ENCRYPTION_KEY", strings.Repeat("e", 32))
	t.Setenv("INTERNAL_API_KEY", "internal-test-key")
	t.Setenv("INTERNAL_API_KEY_REQUIRED", "true")
	gin.SetMode(gin.TestMode)
	r := gin.New()
	initializeRoutes(r, &services.Services{Ai: services.NewAiService(nil, nil)})

	for _, path := range []string{"/ai/resume/rewrite", "/ai/emails/draft"} {
		post := func(header, value string) int {
			req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(`{}`))
			req.Header.Set("Content-Type", "application/json")
			if header != "" {
				req.Header.Set(header, value)
			}
			w := httptest.NewRecorder()
			r.ServeHTTP(w, req)
			return w.Code
		}
		assert.Equal(t, http.StatusUnauthorized, post("Authorization", "Bearer "+tokenFor(t, "user", "access")), path+": a student token")
		assert.Equal(t, http.StatusUnauthorized, post("", ""), path+": nothing")
		assert.Equal(t, http.StatusBadRequest, post("x-api-key", "internal-test-key"), path+": the internal key reaches the handler")
	}
}

// The watch reads how the AI answers with the internal key; nobody else does.
func TestAIHealthIsInternal(t *testing.T) {
	t.Setenv("ITCHI_SECRET_KEY", strings.Repeat("s", 32))
	t.Setenv("ITCHI_ENCRYPTION_KEY", strings.Repeat("e", 32))
	t.Setenv("INTERNAL_API_KEY", "internal-test-key")
	t.Setenv("INTERNAL_API_KEY_REQUIRED", "true")
	gin.SetMode(gin.TestMode)
	r := gin.New()
	initializeRoutes(r, &services.Services{Ai: services.NewAiService(nil, nil)})

	get := func(key string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, "/internal/health/ai", nil)
		if key != "" {
			req.Header.Set("x-api-key", key)
		}
		w := httptest.NewRecorder()
		r.ServeHTTP(w, req)
		return w
	}
	assert.Equal(t, http.StatusUnauthorized, get("").Code)
	w := get("internal-test-key")
	assert.Equal(t, http.StatusOK, w.Code)
	assert.JSONEq(t, `{"consecutive_failures":0,"last_success_at":null,"last_failure_at":null}`, w.Body.String())
}

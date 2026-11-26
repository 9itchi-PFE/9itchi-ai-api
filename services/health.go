package services

import (
	"sync"
	"time"

	"9itchi-ai-api/models/api"
)

// aiHealth follows the calls to the AI providers, for the watch (GET /internal/health/ai): how many failed in a
// row, and when the last one worked or failed. A service without any provider counts its calls as failures.
type aiHealth struct {
	mu       sync.Mutex
	now      func() time.Time
	failures int
	lastOK   *time.Time
	lastFail *time.Time
}

func newAIHealth() *aiHealth { return &aiHealth{now: time.Now} }

// record notes the outcome of one provider call.
func (h *aiHealth) record(err error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	at := h.now().UTC()
	if err == nil {
		h.failures, h.lastOK = 0, &at
		return
	}
	h.failures++
	h.lastFail = &at
}

func (h *aiHealth) snapshot() api.AIHealthResponse {
	h.mu.Lock()
	defer h.mu.Unlock()
	return api.AIHealthResponse{ConsecutiveFailures: h.failures, LastSuccessAt: h.lastOK, LastFailureAt: h.lastFail}
}

// Health is GET /internal/health/ai.
func (s *aiService) Health() api.AIHealthResponse { return s.health.snapshot() }

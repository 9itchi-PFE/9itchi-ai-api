package services

import (
	"context"
	"errors"
	"testing"
	"time"

	"9itchi-ai-api/models/api"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAIHealthCountsFailuresInARow(t *testing.T) {
	llm := &fakeLLM{err: errors.New("provider down")}
	svc := newSvc(llm).(*aiService)
	at := time.Date(2026, 11, 26, 10, 0, 0, 0, time.UTC)
	svc.health.now = func() time.Time { return at }

	assert.Equal(t, api.AIHealthResponse{}, svc.Health(), "nothing asked yet")

	for range 3 {
		_, apiErr := svc.DraftEmail(context.Background(), "u1", api.DraftEmailRequest{JobTitle: "x"})
		require.NotNil(t, apiErr)
	}
	h := svc.Health()
	assert.Equal(t, 3, h.ConsecutiveFailures)
	require.NotNil(t, h.LastFailureAt)
	assert.Nil(t, h.LastSuccessAt)

	llm.err, llm.reply = nil, `{"subject":"s","body":"b"}`
	_, apiErr := svc.DraftEmail(context.Background(), "u1", api.DraftEmailRequest{JobTitle: "x"})
	require.Nil(t, apiErr)
	h = svc.Health()
	assert.Zero(t, h.ConsecutiveFailures, "one call that works resets the count")
	require.NotNil(t, h.LastSuccessAt)
	assert.Equal(t, at, *h.LastSuccessAt)
	assert.NotNil(t, h.LastFailureAt, "the last failure stays known")
}

package services

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"9itchi-ai-api/core"
	"9itchi-ai-api/models/api"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExtractOffer(t *testing.T) {
	llm := &fakeLLM{reply: "Voici :\n```json\n" + `{"is_pfe":true,"title":"Synchronisation hors ligne","company":"","location":"Sfax","description":"Tu conçois un module.",
"stipend_tnd":800,"duration_months":6,"work_mode":"hybride","starts_on":"2027-02-03","closes_on":"15/12/2026",
"skills":["C++"," Linux ","c++","","` + strings.Repeat("x", 51) + `"],"topic":"embedded","pair_ok":true,"apply_email":"RH <rh@novapay.example>"}` + "\n```"}
	res, apiErr := newSvc(llm).ExtractOffer(context.Background(), api.ExtractOfferRequest{
		Text: "  Stage PFE chez Novapay… 800 DT  ", Company: "Novapay Systems", Today: "2026-11-24",
	})
	require.Nil(t, apiErr)
	assert.True(t, res.IsPFE)
	assert.Equal(t, "Novapay Systems", res.Company, "the source's company fills a blank")
	assert.Equal(t, 800, *res.StipendTND)
	assert.Equal(t, "", res.WorkMode, "only on_site, hybrid or remote")
	assert.Equal(t, "2027-02-03", res.StartsOn)
	assert.Equal(t, "", res.ClosesOn, "only YYYY-MM-DD")
	assert.Equal(t, []string{"C++", "Linux"}, res.Skills)
	assert.Equal(t, "", res.ApplyEmail, "a plain address only")
	assert.Contains(t, llm.prompt, "Today: 2026-11-24")
	assert.Contains(t, llm.prompt, "Company on the source: Novapay Systems")
	assert.Contains(t, llm.prompt, "<<<\nStage PFE chez Novapay… 800 DT\n>>>")
	assert.Equal(t, extractOfferSystem, llm.system)
}

func TestExtractOfferBounds(t *testing.T) {
	llm := &fakeLLM{reply: `{"is_pfe":false,"title":"","stipend_tnd":-5,"duration_months":40,"topic":"ai","skills":null}`}
	res, apiErr := newSvc(llm).ExtractOffer(context.Background(), api.ExtractOfferRequest{Text: strings.Repeat("é", api.MaxOfferTextBytes), Title: "Stage"})
	require.Nil(t, apiErr)
	assert.Nil(t, res.StipendTND)
	assert.Nil(t, res.DurationMonths)
	assert.Equal(t, "", res.Topic)
	assert.Equal(t, "Stage", res.Title)
	assert.Equal(t, []string{}, res.Skills)
	assert.LessOrEqual(t, len(llm.prompt), api.MaxOfferTextBytes+200, "long text is cut on a character boundary")

	_, apiErr = newSvc(llm).ExtractOffer(context.Background(), api.ExtractOfferRequest{Text: "  "})
	require.NotNil(t, apiErr)
	assert.Equal(t, http.StatusBadRequest, apiErr.Code)

	_, apiErr = newSvc(&fakeLLM{reply: "pas de JSON"}).ExtractOffer(context.Background(), api.ExtractOfferRequest{Text: "t"})
	require.NotNil(t, apiErr)
	assert.Equal(t, http.StatusBadGateway, apiErr.Code)

	_, apiErr = newSvc(&fakeLLM{err: core.ErrNoProvider}).ExtractOffer(context.Background(), api.ExtractOfferRequest{Text: "t"})
	require.NotNil(t, apiErr)
	assert.Equal(t, http.StatusServiceUnavailable, apiErr.Code)

	_, apiErr = newSvc(&fakeLLM{err: errors.New("down")}).ExtractOffer(context.Background(), api.ExtractOfferRequest{Text: "t"})
	require.NotNil(t, apiErr)
	assert.Equal(t, http.StatusBadGateway, apiErr.Code)
}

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

func TestExtractBook(t *testing.T) {
	llm := &fakeLLM{reply: "```json\n" + `{"company":"Novapay","title":" PFE Book 2027 ","sector":"Fintech","city":"Sfax","summary":"Douze sujets.","year":2027,
"topics":[
 {"ref":"NP-01","page":3,"places":2,"title":"Synchronisation hors ligne","description":"Tu conçois un module.","skills":["Kotlin","kotlin",""],"topic":"mobile","duration_months":6,"stipend_tnd":800,"work_mode":"hybrid","starts_on":"2027-02-03","closes_on":"26/11/2026","pair_ok":true,"apply_email":"pfe@novapay.example"},
 {"ref":"` + strings.Repeat("R", 30) + `","page":9,"places":80,"title":"Détection de fraude","skills":null,"topic":"ai","duration_months":40},
 {"ref":"NP-03","page":4,"title":"  "}
]}` + "\n```"}
	res, apiErr := newSvc(llm).ExtractBook(context.Background(), api.ExtractBookRequest{
		Company: "Novapay Systems", Today: "2026-11-24",
		Pages: []api.BookPage{{Page: 3, Text: " Sujet NP-01… 800 DT par mois "}, {Page: 4, Text: "suite"}, {Page: 5, Text: "   "}},
	})
	require.Nil(t, apiErr)
	assert.Equal(t, "Novapay Systems", res.Company, "the company the team gave wins")
	assert.Equal(t, "PFE Book 2027", res.Title)
	assert.Equal(t, 2027, *res.Year)
	require.Len(t, res.Topics, 2, "a topic without a title is dropped")
	first, second := res.Topics[0], res.Topics[1]
	assert.Equal(t, "NP-01", first.Ref)
	assert.Equal(t, 3, *first.Page)
	assert.Equal(t, 2, *first.Places)
	assert.Equal(t, []string{"Kotlin"}, first.Skills)
	assert.Equal(t, "mobile", first.Topic)
	assert.Equal(t, 800, *first.StipendTND)
	assert.Equal(t, "2027-02-03", first.StartsOn)
	assert.Equal(t, "", first.ClosesOn, "only YYYY-MM-DD")
	assert.True(t, first.PairOK)
	assert.Equal(t, "pfe@novapay.example", first.ApplyEmail)
	assert.Len(t, second.Ref, 20)
	assert.Nil(t, second.Page, "page 9 was not sent: the model made it up")
	assert.Nil(t, second.Places)
	assert.Nil(t, second.DurationMonths)
	assert.Equal(t, "", second.Topic)
	assert.Equal(t, []string{}, second.Skills)
	assert.Equal(t, extractBookSystem, llm.system)
	assert.Contains(t, llm.prompt, "Today: 2026-11-24")
	assert.Contains(t, llm.prompt, "Company given by the team: Novapay Systems")
	assert.Contains(t, llm.prompt, "=== Page 3 ===\nSujet NP-01… 800 DT par mois\n=== Page 4 ===\nsuite\n")
	assert.NotContains(t, llm.prompt, "Page 5", "an empty page is not sent")
}

func TestExtractBookBounds(t *testing.T) {
	ctx := context.Background()
	llm := &fakeLLM{reply: `{"company":"Acme","year":1990,"topics":null}`}
	res, apiErr := newSvc(llm).ExtractBook(ctx, api.ExtractBookRequest{Pages: []api.BookPage{{Page: 1, Text: "Sommaire"}}})
	require.Nil(t, apiErr)
	assert.Equal(t, "Acme", res.Company)
	assert.Nil(t, res.Year)
	assert.Equal(t, []api.ExtractedTopic{}, res.Topics)

	_, apiErr = newSvc(llm).ExtractBook(ctx, api.ExtractBookRequest{Pages: []api.BookPage{{Page: 1, Text: " "}}})
	require.NotNil(t, apiErr)
	assert.Equal(t, http.StatusBadRequest, apiErr.Code)

	_, apiErr = newSvc(llm).ExtractBook(ctx, api.ExtractBookRequest{Pages: []api.BookPage{{Page: 1, Text: strings.Repeat("x", api.MaxBookTextBytes+1)}}})
	require.NotNil(t, apiErr)
	assert.Equal(t, http.StatusRequestEntityTooLarge, apiErr.Code)

	_, apiErr = newSvc(&fakeLLM{reply: "pas de JSON"}).ExtractBook(ctx, api.ExtractBookRequest{Pages: []api.BookPage{{Page: 1, Text: "t"}}})
	require.NotNil(t, apiErr)
	assert.Equal(t, http.StatusBadGateway, apiErr.Code)

	_, apiErr = newSvc(&fakeLLM{err: core.ErrNoProvider}).ExtractBook(ctx, api.ExtractBookRequest{Pages: []api.BookPage{{Page: 1, Text: "t"}}})
	require.NotNil(t, apiErr)
	assert.Equal(t, http.StatusServiceUnavailable, apiErr.Code)

	_, apiErr = newSvc(&fakeLLM{err: errors.New("down")}).ExtractBook(ctx, api.ExtractBookRequest{Pages: []api.BookPage{{Page: 1, Text: "t"}}})
	require.NotNil(t, apiErr)
	assert.Equal(t, http.StatusBadGateway, apiErr.Code)
}

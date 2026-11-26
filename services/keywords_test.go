package services

import (
	"context"
	"strings"
	"testing"

	"9itchi-ai-api/models/api"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCleanKeywords(t *testing.T) {
	in := []string{" React ", "react", "RÉACT", "", "  ", strings.Repeat("x", 41), "Node.js", "Développement  web", "developpement web"}
	assert.Equal(t, []string{"React", "Node.js", "Développement web"}, cleanKeywords(in), "trimmed, deduped without case or accents, long and blank dropped, order kept")

	many := []string{}
	for i := 0; i < 30; i++ {
		many = append(many, "kw"+strings.Repeat("a", i))
	}
	assert.Len(t, cleanKeywords(many), api.MaxKeywords)
	assert.Equal(t, []string{}, cleanKeywords(nil))
}

func TestMatchKeywords(t *testing.T) {
	cases := map[string]struct {
		term, text string
		want       bool
	}{
		"accents":            {"Développement", "stage de developpement web", true},
		"accents reverse":    {"developpement", "Développement web", true},
		"case":               {"REACT", "react et go", true},
		"plural in cv":       {"API", "j'ai conçu des APIs REST", true},
		"plural x":           {"Réseau", "cours de réseaux", true},
		"plural in offer":    {"microservices", "un microservice en go", true},
		"no partial word":    {"Java", "JavaScript et TypeScript", false},
		"no prefix word":     {"Go", "gouvernance", false},
		"c++ vs c":           {"C", "j'utilise C++ et Java", false},
		"c++ found":          {"C++", "C++, Java", true},
		"c++ at end":         {"C++", "langages: java, c++", true},
		"c# found":           {"C#", "projets en C#.", true},
		"c# not c":           {"C#", "langage C", false},
		".net found":         {".NET", "Backend .NET Core", true},
		"node.js found":      {"Node.js", "API Node.js / Express", true},
		"node.js not nodejs": {"Node.js", "nodejs", false},
		"multiword":          {"machine learning", "Machine  Learning avec Python", true},
		"multiword partial":  {"machine learning", "machine", false},
		"arabic substring":   {"تطوير الويب", "لدي خبرة في تطوير الويب والتصميم", true},
		"arabic missing":     {"قواعد البيانات", "تطوير الويب", false},
		"empty":              {"", "x", false},
	}
	for name, c := range cases {
		assert.Equal(t, c.want, termMatches(foldText(c.text), foldText(c.term)), name)
	}
}

func TestMatchKeywordsOrderAndCoverage(t *testing.T) {
	kw := []string{"Docker", "React", "C++", "Kubernetes"}
	res, cov := matchKeywords(kw, "Projet React et C++ sous Linux")
	assert.Equal(t, []string{"React", "C++"}, res.Matched)
	assert.Equal(t, []string{"Docker", "Kubernetes"}, res.Missing)
	assert.Equal(t, 50, cov)

	res, cov = matchKeywords([]string{"a1", "b2", "c3"}, "a1")
	assert.Equal(t, 33, cov, "integer percent, rounded down")
	assert.Len(t, res.Missing, 2)

	res, cov = matchKeywords(nil, "anything")
	assert.Equal(t, 0, cov)
	assert.Equal(t, []string{}, res.Matched)
	assert.Equal(t, []string{}, res.Missing)
}

func TestMatchJobsKeywords(t *testing.T) {
	llm := &fakeLLM{reply: `{"score": 60, "strengths": ["a"], "gaps": [], "advice": "x", "keywords": ["Docker", "react", "REACT", "C++", "` + strings.Repeat("z", 50) + `"]}`}
	req := api.MatchJobsRequest{Job: api.ATSJob{Title: "Stage"}, Candidate: "React et C++"}
	res, apiErr := newSvc(llm).MatchJobs(context.Background(), req)
	require.Nil(t, apiErr)
	assert.Equal(t, 60, res.Score, "score stays the model's")
	assert.Equal(t, []string{"react", "C++"}, res.Keywords.Matched)
	assert.Equal(t, []string{"Docker"}, res.Keywords.Missing)
	assert.Equal(t, 66, res.KeywordCoverage)
	assert.Contains(t, llm.system, `"keywords"`)

	res, apiErr = newSvc(&fakeLLM{reply: `{"score": 60, "strengths": ["a"], "gaps": [], "advice": "x"}`}).MatchJobs(context.Background(), req)
	require.Nil(t, apiErr, "a reply without keywords is still valid")
	assert.Equal(t, api.MatchKeywords{Matched: []string{}, Missing: []string{}}, res.Keywords)
	assert.Equal(t, 0, res.KeywordCoverage)
}

func TestRewriteWarnings(t *testing.T) {
	orig := "Développé une page de réservation en React pour 12 clients"
	assert.Equal(t, []string{}, rewriteWarnings(orig, []string{"Conçu une page de réservation en React pour 12 clients"}))
	assert.Equal(t, []string{api.WarnNewNumbers}, rewriteWarnings(orig, []string{"Conçu une page en React pour 12 clients, +40%"}))
	assert.Equal(t, []string{}, rewriteWarnings("Gain de 12,5% de vitesse sur le site", []string{"Gain de 12.5 pourcent de vitesse sur le site"}), "same digits in another format")
	assert.Equal(t, []string{}, rewriteWarnings("Utilisé par ١٢ clients au total ici", []string{"Utilisé par 12 clients"}), "Arabic-Indic digits normalised")
	assert.Equal(t, []string{}, rewriteWarnings(orig, []string{"Utilisé pour [NOMBRE] clients"}), "placeholders are not numbers")

	long := strings.Repeat("mot ", 20)
	assert.Equal(t, []string{api.WarnTooLong}, rewriteWarnings("un deux trois quatre cinq", []string{long}))
	assert.Equal(t, []string{}, rewriteWarnings("un deux trois quatre", []string{long}), "original under five words is not checked")
	assert.Equal(t, []string{}, rewriteWarnings("un deux trois quatre cinq", []string{"un deux trois quatre cinq six sept huit neuf"}), "exactly 1.8x is fine")
	assert.Equal(t, []string{api.WarnNewNumbers, api.WarnTooLong}, rewriteWarnings("un deux trois quatre cinq", []string{long + "99"}))
}

func TestRewriteSectionWarnings(t *testing.T) {
	llm := &fakeLLM{reply: `{"suggestions":["Développé la page de réservation, utilisée par 300 clients."]}`}
	res, apiErr := newSvc(llm).RewriteSection(context.Background(), "u1", api.RewriteSectionRequest{Section: "bullet", Text: "page de réservation en React"})
	require.Nil(t, apiErr)
	assert.Equal(t, []string{api.WarnNewNumbers}, res.Warnings)
	assert.Contains(t, llm.system, "Truthfulness")

	res, apiErr = newSvc(&fakeLLM{reply: `{"suggestions":["Conçu la page de réservation."]}`}).RewriteSection(context.Background(), "u1", api.RewriteSectionRequest{Section: "summary", Text: "page de réservation en React"})
	require.Nil(t, apiErr)
	assert.Equal(t, []string{}, res.Warnings, "always present")
}

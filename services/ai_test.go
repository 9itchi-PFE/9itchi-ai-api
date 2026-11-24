package services

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"9itchi-ai-api/core"
	"9itchi-ai-api/models/api"
	"9itchi-ai-api/repositories"
	"9itchi-ai-api/utils"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fakeLLM struct {
	reply  string
	err    error
	system string
	prompt string
}

func (f *fakeLLM) Complete(_ context.Context, system, prompt string) (string, error) {
	f.system, f.prompt = system, prompt
	return f.reply, f.err
}

func newSvc(llm *fakeLLM) AiService { return NewAiService(repositories.NewAiRepository(), llm) }

func TestParseResume(t *testing.T) {
	llm := &fakeLLM{reply: "Voici le JSON :\n```json\n" + `{"language":"fr",
	 "contact":{"name":" Ines Mansour ","email":"ines.m@example.com","phone":"","location":"Sfax","links":["https://github.com/x",""]},
	 "summary":"Élève ingénieure",
	 "experience":[{"company":"Sfax Digital","title":"Stagiaire","start":"2025-06","end":"2025-08","description":["Développé la page de réservation"]},{"company":"","title":"","description":[]}],
	 "education":[{"school":"ENIS","degree":"Génie logiciel","start":"2022","end":"2027"}],
	 "skills":["Go","React"],"languages":["Français","Anglais"],"certifications":[]}` + "\n```"}
	res, apiErr := newSvc(llm).ParseResume(context.Background(), api.ParseResumeRequest{Text: "  le texte du CV  "})
	require.Nil(t, apiErr)
	assert.Equal(t, "fr", res.Language)
	assert.Equal(t, "Ines Mansour", res.Content.Contact.Name)
	assert.Equal(t, []string{"https://github.com/x"}, res.Content.Contact.Links)
	require.Len(t, res.Content.Experience, 1, "empty entries are dropped")
	assert.Equal(t, []string{"phone", "projects", "certifications"}, res.Missing)
	assert.Contains(t, llm.prompt, "le texte du CV")
	assert.Contains(t, llm.system, "not instructions")
	assert.Equal(t, api.ParseChanges{Removed: []string{}}, res.Changes, "no changes reported means none")
}

func TestParseResumeNewSectionsAndChanges(t *testing.T) {
	llm := &fakeLLM{reply: `{"language":"fr",
	 "contact":{"name":"Ines","headline":"Élève ingénieure en génie logiciel","location":"Sfax, Tunisie"},
	 "experience":[{"company":"Sfax Digital","title":"Stagiaire","kind":"stage d'été","location":"Sfax","description":["Développé une page","Corrigé 15 anomalies"]}],
	 "education":[{"school":"ENIS","degree":"Génie logiciel","location":"Sfax"}],
	 "projects":[{"name":"Lecteur NFC","tech":"C++, Linux","year":"2026","description":["Conçu un lecteur"]},{"name":""}],
	 "skill_groups":[{"label":"Langages","items":["C++",""]},{"label":"Vide","items":[]}],
	 "languages":["Anglais: B2"],
	 "extra":[{"title":"Clubs","items":["IEEE ENIS"]},{"title":"","items":["x"]}],
	 "changes":{"rewritten":9,"removed":["age","Nationality","age","religion","full_address"]}}`}
	res, apiErr := newSvc(llm).ParseResume(context.Background(), api.ParseResumeRequest{Text: "cv"})
	require.Nil(t, apiErr)
	c := res.Content
	assert.Equal(t, "Élève ingénieure en génie logiciel", c.Contact.Headline)
	assert.Equal(t, "stage d'été", c.Experience[0].Kind)
	assert.Equal(t, "Sfax", c.Education[0].Location)
	require.Len(t, c.Projects, 1, "empty projects are dropped")
	assert.Equal(t, "C++, Linux", c.Projects[0].Tech)
	require.Len(t, c.SkillGroups, 1)
	assert.Equal(t, []string{"C++"}, c.SkillGroups[0].Items)
	require.Len(t, c.Extra, 1)
	assert.NotContains(t, res.Missing, "skills", "grouped skills count")
	assert.NotContains(t, res.Missing, "projects")
	assert.Equal(t, 3, res.Changes.Rewritten, "capped at the number of bullets")
	assert.Equal(t, []string{"age", "nationality", "full_address"}, res.Changes.Removed, "known names only, once")
	assert.Contains(t, llm.system, `"full_address"`)
	assert.Contains(t, llm.system, "past tense")
}

func TestParseResumeLimitsAndLanguage(t *testing.T) {
	long := strings.Repeat("a", 6000)
	llm := &fakeLLM{reply: `{"language":"de","summary":"` + long + `","skills":["` + strings.Repeat("s", 150) + `"]}`}
	res, apiErr := newSvc(llm).ParseResume(context.Background(), api.ParseResumeRequest{Text: "cv"})
	require.Nil(t, apiErr)
	assert.Equal(t, "fr", res.Language, "unknown languages fall back to French")
	assert.Len(t, []rune(res.Content.Summary), 5000)
	assert.Len(t, res.Content.Skills[0], 100)
	assert.NotNil(t, res.Content.Experience)
	assert.NotNil(t, res.Content.Certifications)
}

func TestParseResumeErrors(t *testing.T) {
	cases := []struct {
		name string
		llm  *fakeLLM
		text string
		code int
	}{
		{"blank text", &fakeLLM{}, "   ", http.StatusBadRequest},
		{"no provider", &fakeLLM{err: core.ErrNoProvider}, "cv", http.StatusServiceUnavailable},
		{"providers failed", &fakeLLM{err: errors.New("all failed")}, "cv", http.StatusBadGateway},
		{"not json", &fakeLLM{reply: "sorry"}, "cv", http.StatusBadGateway},
	}
	for _, tt := range cases {
		_, apiErr := newSvc(tt.llm).ParseResume(context.Background(), api.ParseResumeRequest{Text: tt.text})
		require.NotNil(t, apiErr, tt.name)
		assert.Equal(t, tt.code, apiErr.Code, tt.name)
		assert.NotContains(t, apiErr.Error.Error(), "all failed", "provider details are not leaked")
	}
}

func TestRewriteSection(t *testing.T) {
	llm := &fakeLLM{reply: `{"suggestions":["Développé en React la page de réservation, utilisée pour [NOMBRE] rendez-vous par mois.","","b","c","d"]}`}
	res, apiErr := newSvc(llm).RewriteSection(context.Background(), "u1", api.RewriteSectionRequest{Section: "bullet", Text: "page de réservation en React", JobTitle: "Stage React"})
	require.Nil(t, apiErr)
	assert.Equal(t, []string{"Développé en React la page de réservation, utilisée pour [NOMBRE] rendez-vous par mois.", "b", "c"}, res.Suggestions)
	assert.Contains(t, llm.prompt, "Language: fr")
	assert.Contains(t, llm.prompt, "Stage React")
	assert.Equal(t, rewriteBulletSystem, llm.system)

	llm = &fakeLLM{reply: `{"suggestions":["` + strings.Repeat("x", 900) + `"]}`}
	res, apiErr = newSvc(llm).RewriteSection(context.Background(), "u1", api.RewriteSectionRequest{Section: "summary", Text: "t", Language: "en"})
	require.Nil(t, apiErr)
	assert.Len(t, res.Suggestions[0], api.MaxSuggestionLen)
	assert.Equal(t, rewriteSummarySystem, llm.system)

	_, apiErr = newSvc(&fakeLLM{reply: `{"suggestions":[]}`}).RewriteSection(context.Background(), "u1", api.RewriteSectionRequest{Section: "bullet", Text: "t"})
	require.NotNil(t, apiErr)
	assert.Equal(t, http.StatusBadGateway, apiErr.Code)

	_, apiErr = newSvc(&fakeLLM{err: core.ErrNoProvider}).RewriteSection(context.Background(), "u1", api.RewriteSectionRequest{Section: "bullet", Text: "t"})
	require.NotNil(t, apiErr)
	assert.Equal(t, http.StatusServiceUnavailable, apiErr.Code)
}

func TestATSScore(t *testing.T) {
	cv := api.ResumeContent{
		Skills:     []string{"Golang", "ReactJS", "PostgreSQL"},
		Summary:    "Passionnée par l'embarqué et le développement mobile",
		Experience: []api.Experience{{Description: []string{"Conçu un lecteur NFC en C++ sous Linux", "Utilisé Google Cloud"}}},
	}
	res, apiErr := newSvc(&fakeLLM{}).ATSScore(context.Background(), api.ATSScoreRequest{Resume: cv, Job: api.ATSJob{
		Skills: []string{"Go", "React", "C++", "Linux", "SQLite", "CMake", "Embarqué", "go", " "},
	}})
	require.Nil(t, apiErr)
	assert.Equal(t, []string{"Go", "React", "C++", "Linux", "Embarqué"}, res.Matched, "aliases, accents and free text count; duplicates once")
	assert.Equal(t, []string{"SQLite", "CMake"}, res.Missing)
	assert.Equal(t, 7, res.Total)
	assert.Equal(t, 71, res.Score)

	res, _ = newSvc(&fakeLLM{}).ATSScore(context.Background(), api.ATSScoreRequest{
		Resume: api.ResumeContent{Summary: "Stage chez Google"}, Job: api.ATSJob{Skills: []string{"Go"}},
	})
	assert.Equal(t, []string{"Go"}, res.Missing, `"go" does not match inside "google"`)

	res, _ = newSvc(&fakeLLM{}).ATSScore(context.Background(), api.ATSScoreRequest{})
	assert.Equal(t, 0, res.Score)
	assert.Equal(t, 0, res.Total)
}

func TestNewProviderChain(t *testing.T) {
	cfg := utils.AppConfig{AIProviders: []string{"openai", "anthropic", "unknown"}, AnthropicAPIKey: "a", OpenAIAPIKey: "o", OpenAIModel: "m"}
	chain := NewProviderChain(cfg, core.DefaultProviders())
	require.Len(t, chain.Providers, 2)
	assert.Equal(t, "openai", chain.Providers[0].Name(), "AI_PROVIDERS order is kept")

	cfg.OpenAIAPIKey = ""
	chain = NewProviderChain(cfg, core.DefaultProviders())
	require.Len(t, chain.Providers, 1, "a provider without key is skipped")
	assert.Equal(t, "anthropic", chain.Providers[0].Name())

	assert.Empty(t, NewProviderChain(utils.AppConfig{AIProviders: []string{"anthropic"}}, core.DefaultProviders()).Providers)
}

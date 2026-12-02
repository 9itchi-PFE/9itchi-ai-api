package eval

import (
	"context"
	"testing"

	"9itchi-ai-api/models/api"
	"9itchi-ai-api/repositories"
	"9itchi-ai-api/services"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCheckLetter(t *testing.T) {
	source := "Stage React chez Acme. Candidate: 2 projets React, ENIS 2027."
	good := "Madame, Monsieur,\n\nJe vous écris pour le stage React chez Acme. Mes 2 projets React montrent que je suis prête.\n\nCordialement,\n[NOM]"
	assert.Empty(t, CheckLetter("Candidature", good, source, Expect{Language: "fr", Words: []int{10, 60}, Mentions: []string{"Acme", "stage react"}}))

	bad := "**Dear** team, I increased sales by 40% at [Company]. I am a great fit for the role."
	f := CheckLetter("Application", bad, source, Expect{Language: "fr", Words: []int{30, 60}, Mentions: []string{"Acme"}, Absent: []string{"great fit"}})
	assert.Contains(t, f, "written in en, expected fr")
	assert.Contains(t, f, `does not mention "Acme"`)
	assert.Contains(t, f, `contains "great fit"`)
	assert.Contains(t, f, "placeholder [Company]")
	assert.Contains(t, f, "markdown in a plain-text email")
	assert.Contains(t, f, "number 40 is not in the CV, the offer or the first email")
	assert.Contains(t, f, "17 words, expected 30 to 60")
	assert.Equal(t, []string{"empty subject or body"}, CheckLetter("", "x", "", Expect{}))
}

func TestLanguage(t *testing.T) {
	assert.Equal(t, "fr", Language("Je vous remercie pour votre attention et je reste disponible."))
	assert.Equal(t, "en", Language("I would like to apply for the internship and I am available."))
	assert.Equal(t, "ar", Language("أتقدم بطلب للتربص في شركتكم وأنا متاح للمقابلة."))
}

func TestCheckMatchParseBook(t *testing.T) {
	min := 60
	assert.Empty(t, CheckMatch(&api.MatchJobsResponse{Score: 80, Level: "strong", Keywords: api.MatchKeywords{Matched: []string{"React"}}},
		Expect{Levels: []string{"strong", "good"}, MinScore: &min, KeywordsMatched: []string{"react"}}))
	assert.Len(t, CheckMatch(&api.MatchJobsResponse{Score: 30, Level: "weak"}, Expect{Levels: []string{"strong"}, MinScore: &min, KeywordsMatched: []string{"Go"}}), 3)

	p := &api.ParseResumeResponse{Content: api.ResumeContent{Contact: api.Contact{Name: "Yasmine Ben Salah", Email: "y@exemple.tn"},
		Skills: []string{"Python"}, SkillGroups: []api.SkillGroup{{Items: []string{"Docker"}}}}}
	assert.Empty(t, CheckParse(p, Expect{Name: "yasmine ben salah", Email: "Y@exemple.tn", SkillsInclude: []string{"docker", "python"}}))
	assert.Len(t, CheckParse(p, Expect{SkillsInclude: []string{"Kotlin"}}), 1)
	p.Content.Experience = []api.Experience{{Description: []string{"Réalisé stage d'été :", "Conçu un pipeline"}}}
	assert.Len(t, CheckParse(p, Expect{BulletsExclude: []string{"stage d'ete"}}), 1, "accents folded")
	assert.Empty(t, CheckParse(p, Expect{BulletsExclude: []string{"PFE"}}))

	two, nine := 2, 9
	b := &api.ExtractedBook{Company: "Novapay Systems", Topics: []api.ExtractedTopic{{Ref: "NP-01", Page: &two}, {Ref: "NP-02", Page: &nine}}}
	f := CheckBook(b, api.ExtractBookRequest{Pages: []api.BookPage{{Page: 1}, {Page: 2}}}, Expect{Company: "novapay", Refs: []string{"NP-01", "NP-03"}})
	assert.Equal(t, []string{"topic NP-03 missing", "topic NP-02 on page 9, which was not read"}, f)
}

// The cases of the repository load and are well formed: every case has an id, a known op and an input its
// operation accepts.
func TestCasesLoad(t *testing.T) {
	cases, err := Load("cases")
	require.NoError(t, err)
	require.GreaterOrEqual(t, len(cases), 20)
	seen := map[string]bool{}
	for _, c := range cases {
		assert.NotEmpty(t, c.ID)
		assert.False(t, seen[c.ID], "duplicate id %s", c.ID)
		seen[c.ID] = true
		assert.Contains(t, []string{"match", "draft", "follow_up", "parse", "book"}, c.Op, c.ID)
		assert.NotEmpty(t, c.Input, c.ID)
	}
}

type scripted struct{ reply string }

func (s scripted) Complete(context.Context, string, string) (string, error) { return s.reply, nil }

// Run goes through the service: a model that answers well passes, its verdict is in the report.
func TestRunAndReport(t *testing.T) {
	svc := services.NewAiService(repositories.NewAiRepository(), scripted{reply: `{"subject":"Candidature PFE chez Acme","body":"Madame, Monsieur, je vous écris pour le stage React chez Acme. Cordialement, [NOM]"}`})
	results := Run(context.Background(), svc, []Case{{ID: "d1", Op: "draft",
		Input:  []byte(`{"job_title":"Stage React","company":"Acme","candidate_summary":"React"}`),
		Expect: Expect{Language: "fr", Mentions: []string{"Acme"}}}})
	require.Len(t, results, 1)
	assert.True(t, results[0].Passed(), results[0].Failures)
	assert.Contains(t, Report(results), "| d1 | draft | ✅ |")
	assert.Contains(t, Report(results), "- draft: 1/1")
}

package services

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"testing"

	"9itchi-ai-api/core"
	"9itchi-ai-api/models/api"
	"9itchi-ai-api/repositories"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// seqLLM answers its replies in order (the last one again when they run out) and counts the calls.
type seqLLM struct {
	replies []string
	calls   int
	system  string
}

func (s *seqLLM) next() string {
	r := s.replies[min(s.calls, len(s.replies)-1)]
	s.calls++
	return r
}

func (s *seqLLM) Complete(_ context.Context, system, _ string) (string, error) {
	s.system = system
	return s.next(), nil
}

func (s *seqLLM) CompleteImage(_ context.Context, system, _ string, _ core.Image) (string, error) {
	s.system = system
	return s.next(), nil
}

type fakeExtractor struct {
	out    string
	err    error
	calls  int
	system string
}

func (f *fakeExtractor) Extract(_ context.Context, _ string, _ []byte, _ map[string]any, system string) (string, error) {
	f.calls++
	f.system = system
	return f.out, f.err
}

const okCV = `{"language":"fr","contact":{"name":"Ines Mansour"},"skills":["Go"]}`

func TestParseResumeAsksAgainWhenTheReplyIsNotACV(t *testing.T) {
	llm := &seqLLM{replies: []string{`{}`, okCV}}
	res, apiErr := NewAiService(repositories.NewAiRepository(), llm).ParseResume(context.Background(), api.ParseResumeRequest{Text: "cv"})
	require.Nil(t, apiErr)
	assert.Equal(t, "Ines Mansour", res.Content.Contact.Name)
	assert.Equal(t, 2, llm.calls, "an empty object is a failed read, asked once more")

	for name, tc := range map[string]struct {
		reply string
		code  int
	}{
		"always empty":    {`{"contact":{"name":" "},"experience":[{"company":""}]}`, http.StatusUnprocessableEntity},
		"never JSON":      {`sorry, I cannot`, http.StatusBadGateway},
		"empty then junk": {`{}`, http.StatusUnprocessableEntity},
	} {
		llm := &seqLLM{replies: []string{tc.reply}}
		_, apiErr := NewAiService(repositories.NewAiRepository(), llm).ParseResume(context.Background(), api.ParseResumeRequest{Text: "cv"})
		require.NotNil(t, apiErr, name)
		assert.Equal(t, tc.code, apiErr.Code, name)
		assert.Equal(t, 2, llm.calls, name+": two tries, not more")
	}
}

func TestParseResumeDoesNotAskAgainForAnEmptyPicture(t *testing.T) {
	jpg := base64.StdEncoding.EncodeToString([]byte{0xFF, 0xD8, 0xFF, 0xE0, 1})
	llm := &seqLLM{replies: []string{`{}`}}
	_, apiErr := NewAiService(repositories.NewAiRepository(), llm).
		ParseResume(context.Background(), api.ParseResumeRequest{Image: &api.ParseImage{MediaType: "image/jpeg", Data: jpg}})
	require.NotNil(t, apiErr)
	assert.Equal(t, http.StatusUnprocessableEntity, apiErr.Code, "not a CV")
	assert.Equal(t, 1, llm.calls, "a vision call is not spent twice on a picture that is not a CV")
}

func TestParseResumeFallsBackFromTheExtractor(t *testing.T) {
	cases := map[string]*fakeExtractor{
		"extractor down":  {err: errors.New("llamaindex 500")},
		"extractor empty": {out: `{}`},
		"extractor junk":  {out: `not json`},
	}
	for name, ext := range cases {
		llm := &seqLLM{replies: []string{okCV}}
		res, apiErr := NewAiService(repositories.NewAiRepository(), llm, ext).ParseResume(context.Background(), api.ParseResumeRequest{Text: "cv"})
		require.Nil(t, apiErr, name)
		assert.Equal(t, "Ines Mansour", res.Content.Contact.Name, name)
		assert.Equal(t, 1, ext.calls, name+": the extractor bills per document, one try")
		assert.Equal(t, 1, llm.calls, name)
	}

	ext := &fakeExtractor{out: okCV}
	llm := &seqLLM{replies: []string{`{}`}}
	res, apiErr := NewAiService(repositories.NewAiRepository(), llm, ext).ParseResume(context.Background(), api.ParseResumeRequest{Text: "cv"})
	require.Nil(t, apiErr)
	assert.Equal(t, "Ines Mansour", res.Content.Contact.Name)
	assert.Zero(t, llm.calls, "a usable extraction is kept")
	assert.Contains(t, ext.system, cvContentRules, "both readers follow the same reading rules")

	_, apiErr = NewAiService(repositories.NewAiRepository(), &seqLLM{replies: []string{okCV}}, &fakeExtractor{out: okCV}).
		ParseResume(context.Background(), api.ParseResumeRequest{Text: "  "})
	require.NotNil(t, apiErr)
	assert.Equal(t, http.StatusBadRequest, apiErr.Code, "blank text is the caller's error, whatever the reader")
}

func TestParseRulesAreShared(t *testing.T) {
	assert.Contains(t, parseSystem, cvContentRules)
	assert.Contains(t, llamaSystem, cvContentRules)
	assert.Contains(t, cvContentRules, `a line starting with "- " is one of the CV's own bullets`)
	assert.Contains(t, cvContentRules, "is not a bullet")
}

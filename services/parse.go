package services

import (
	"context"
	"net/http"
	"strings"

	"9itchi-ai-api/models"
	"9itchi-ai-api/models/api"
	"9itchi-ai-api/utils"
)

// cvReader is one way of reading a CV into the JSON of parseSystem. ParseResume tries the readers in order and
// keeps the first usable CV; adding a reader (OCR, another extractor) does not touch ParseResume.
type cvReader struct {
	name string
	// attempts is how many times a reply that is not a usable CV (unreadable JSON, nothing found) is asked again
	// in all. A failed call is not repeated here: the provider chain already falls back across providers.
	attempts int
	read     func(ctx context.Context, req api.ParseResumeRequest) (string, *models.ApiError)
}

// cvReaders is the provider chain first, in AI_PROVIDERS order (Groq, then Gemini, then OpenAI; two tries: a model
// sometimes answers an empty or broken object once), then LlamaIndex Extract when configured, as the last resort
// (one try: it bills per document).
func (s *aiService) cvReaders() []cvReader {
	readers := []cvReader{{name: "model", attempts: 2, read: s.readWithModel}}
	if s.ext != nil {
		readers = append(readers, cvReader{name: "llamaindex", attempts: 1, read: s.readWithExtractor})
	}
	return readers
}

// ParseResume reads a CV (text or picture) into resume-api's content. A reply is used only when it decodes and
// holds some CV content; otherwise it is asked again, then the next reader is tried. The error is the last
// reader's: 400 bad input, 503 no AI, 502 provider error or unreadable reply, 422 no CV content found.
func (s *aiService) ParseResume(ctx context.Context, req api.ParseResumeRequest) (*api.ParseResumeResponse, *models.ApiError) {
	source := strings.TrimSpace(req.Text)
	if req.Image != nil {
		source = "" // a picture has no text the rules can compare with
	}
	var last *models.ApiError
	for _, r := range s.cvReaders() {
		for try := 1; try <= r.attempts && ctx.Err() == nil; try++ {
			reply, apiErr := r.read(ctx, req)
			if apiErr != nil && apiErr.Code == http.StatusBadRequest {
				return nil, apiErr // the caller's input (blank text, bad picture): no other reader can do better
			}
			if apiErr != nil {
				last = apiErr
				break
			}
			res, bad := readParsed(reply, source)
			if bad == nil {
				return res, nil
			}
			utils.Logger.Logger.Warnw("ai parse: unusable reply", "reader", r.name, "try", try, "error", bad.Error)
			last = bad
			if bad.Code == http.StatusUnprocessableEntity && req.Image != nil {
				break // an empty read of a picture usually means it is not a CV: asking again costs a vision call
			}
		}
	}
	return nil, last
}

// readWithExtractor sends the CV to LlamaIndex Extract with the shared reading rules.
func (s *aiService) readWithExtractor(ctx context.Context, req api.ParseResumeRequest) (string, *models.ApiError) {
	name, data := "cv.txt", []byte(strings.TrimSpace(req.Text))
	if req.Image != nil {
		img, bad := decodeImage(req.Image)
		if bad != nil {
			return "", bad
		}
		name, data = "cv.png", img.Data
		if img.MediaType == "image/jpeg" {
			name = "cv.jpg"
		}
	}
	if len(data) == 0 {
		return "", apiError(http.StatusBadRequest, "text is empty")
	}
	out, err := s.ext.Extract(ctx, name, data, resumeSchema(), llamaSystem)
	if err != nil {
		utils.Logger.Logger.Warnw("llamaindex extract failed, falling back", "error", err)
		return "", apiError(http.StatusBadGateway, "AI provider error")
	}
	return out, nil
}

// readWithModel asks the provider chain: a picture goes to the providers that read images, text to all.
func (s *aiService) readWithModel(ctx context.Context, req api.ParseResumeRequest) (string, *models.ApiError) {
	if req.Image != nil {
		img, bad := decodeImage(req.Image)
		if bad != nil {
			return "", bad
		}
		return s.completeImage(ctx, "parse_image", parseSystem, parseImagePrompt, img)
	}
	text := strings.TrimSpace(req.Text)
	if text == "" {
		return "", apiError(http.StatusBadRequest, "text is empty")
	}
	return s.complete(ctx, "parse", parseSystem, "CV text:\n<<<\n"+text+"\n>>>")
}

// readParsed decodes a reader's reply, fits it to resume-api's limits, applies the content rules and checks
// that some CV content was found.
func readParsed(reply, source string) (*api.ParseResumeResponse, *models.ApiError) {
	var parsed struct {
		Language string           `json:"language"`
		Changes  api.ParseChanges `json:"changes"`
		api.ResumeContent
	}
	if err := decodeJSON(reply, &parsed); err != nil {
		return nil, apiError(http.StatusBadGateway, "AI provider error")
	}
	content := cleanContent(parsed.ResumeContent)
	applyContentRules(&content, source)
	if !hasCVContent(content) {
		return nil, apiError(http.StatusUnprocessableEntity, "no CV content found")
	}
	lang := parsed.Language
	if lang != "fr" && lang != "en" && lang != "ar" {
		lang = "fr"
	}
	return &api.ParseResumeResponse{Content: content, Language: lang, Missing: missingSections(content), Changes: cleanChanges(parsed.Changes, content)}, nil
}

// hasCVContent reports whether anything a CV shows was found: an empty object ({}) is a failed read, not a
// blank CV to store.
func hasCVContent(c api.ResumeContent) bool {
	return c.Contact.Name != "" || c.Contact.Email != "" || c.Contact.Phone != "" || c.Summary != "" ||
		len(c.Experience) > 0 || len(c.Education) > 0 || len(c.Projects) > 0 || len(c.Skills) > 0 ||
		len(c.SkillGroups) > 0 || len(c.Languages) > 0 || len(c.Certifications) > 0 || len(c.Extra) > 0
}

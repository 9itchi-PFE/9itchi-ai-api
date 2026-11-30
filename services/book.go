package services

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"9itchi-ai-api/models"
	"9itchi-ai-api/models/api"
	"9itchi-ai-api/utils"
)

// maxBookTopics bounds the topics kept from one run of pages.
const maxBookTopics = 60

// ExtractBook reads a run of pages of a PFE book into the book's own details and the topics that start on those
// pages. A long book is sent in several calls; the caller puts the answers together.
func (s *aiService) ExtractBook(ctx context.Context, req api.ExtractBookRequest) (*api.ExtractedBook, *models.ApiError) {
	pages := map[int]bool{}
	size := 0
	var b strings.Builder
	today := req.Today
	if today == "" {
		today = time.Now().UTC().Format("2006-01-02")
	}
	b.WriteString("Today: " + today + "\n")
	if c := strings.TrimSpace(req.Company); c != "" {
		b.WriteString("Company given by the team: " + c + "\n")
	}
	for _, p := range req.Pages {
		text := strings.TrimSpace(p.Text)
		if text == "" {
			continue
		}
		pages[p.Page] = true
		size += len(text)
		fmt.Fprintf(&b, "=== Page %d ===\n%s\n", p.Page, text)
	}
	if len(pages) == 0 {
		return nil, apiError(http.StatusBadRequest, "pages are empty")
	}
	if size > api.MaxBookTextBytes {
		return nil, apiError(http.StatusRequestEntityTooLarge, "too much text: send fewer pages")
	}
	reply, apiErr := s.complete(ctx, "extract_book", extractBookSystem, b.String())
	if apiErr != nil {
		return nil, apiErr
	}
	var out api.ExtractedBook
	if err := decodeJSON(reply, &out); err != nil {
		utils.Logger.Logger.Warnw("ai extract book: unreadable reply", "error", err)
		return nil, apiError(http.StatusBadGateway, "AI provider error")
	}
	cleaned := cleanBook(out, req, pages)
	return &cleaned, nil
}

// cleanBook keeps only values job-api accepts, so a model slip never rejects a topic.
func cleanBook(b api.ExtractedBook, req api.ExtractBookRequest, pages map[int]bool) api.ExtractedBook {
	b.Company = clip(firstNonEmpty(req.Company, b.Company), 200)
	b.Title = clip(strings.TrimSpace(b.Title), 200)
	b.Sector = clip(strings.TrimSpace(b.Sector), 80)
	b.City = clip(strings.TrimSpace(b.City), 80)
	b.Summary = clip(strings.TrimSpace(b.Summary), 1000)
	if b.Year != nil && (*b.Year < 2020 || *b.Year > 2100) {
		b.Year = nil
	}
	var text strings.Builder
	for _, p := range req.Pages {
		text.WriteString(p.Text)
		text.WriteByte('\n')
	}
	topics := []api.ExtractedTopic{}
	for _, t := range b.Topics {
		// A euro amount is no dinar amount (« Gratification : 1700 € par mois » in a French book).
		if t.StipendTND != nil && !stipendInTND(text.String(), *t.StipendTND) {
			t.StipendTND = nil
		}
		o := cleanOffer(api.ExtractedOffer{Title: t.Title, Location: t.Location, Description: t.Description, StipendTND: t.StipendTND,
			DurationMonths: t.DurationMonths, WorkMode: t.WorkMode, StartsOn: t.StartsOn, ClosesOn: t.ClosesOn, Skills: t.Skills,
			Topic: t.Topic, ApplyEmail: t.ApplyEmail}, api.ExtractOfferRequest{})
		if o.Title == "" {
			continue
		}
		t.Title, t.Location, t.Description, t.StipendTND, t.DurationMonths = o.Title, o.Location, o.Description, o.StipendTND, o.DurationMonths
		t.WorkMode, t.StartsOn, t.ClosesOn, t.Skills, t.Topic, t.ApplyEmail = o.WorkMode, o.StartsOn, o.ClosesOn, o.Skills, o.Topic, o.ApplyEmail
		t.Ref = clip(strings.TrimSpace(t.Ref), 20)
		// A page the model was not given is a page it made up.
		if t.Page != nil && !pages[*t.Page] {
			t.Page = nil
		}
		if t.Places != nil && (*t.Places < 1 || *t.Places > 50) {
			t.Places = nil
		}
		topics = append(topics, t)
		if len(topics) == maxBookTopics {
			break
		}
	}
	b.Topics = topics
	return b
}

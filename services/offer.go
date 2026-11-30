package services

import (
	"context"
	"net/http"
	"net/mail"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"9itchi-ai-api/models"
	"9itchi-ai-api/models/api"
	"9itchi-ai-api/utils"
)

var offerTopics = []string{"embedded", "web", "mobile", "data", "cloud", "security", "networks"}

const maxOfferSkills = 15

// ExtractOffer reads one offer (careers page or LinkedIn post) into the fields of a PFE offer.
func (s *aiService) ExtractOffer(ctx context.Context, req api.ExtractOfferRequest) (*api.ExtractedOffer, *models.ApiError) {
	text := strings.TrimSpace(req.Text)
	if text == "" {
		return nil, apiError(http.StatusBadRequest, "text is empty")
	}
	if len(text) > api.MaxOfferTextBytes {
		text = text[:api.MaxOfferTextBytes]
		for !utf8.ValidString(text) {
			text = text[:len(text)-1]
		}
	}
	today := req.Today
	if today == "" {
		today = time.Now().UTC().Format("2006-01-02")
	}
	var b strings.Builder
	b.WriteString("Today: " + today + "\n")
	for _, kv := range [][2]string{{"Title on the source", req.Title}, {"Company on the source", req.Company}, {"Location on the source", req.Location}} {
		if v := strings.TrimSpace(kv[1]); v != "" {
			b.WriteString(kv[0] + ": " + v + "\n")
		}
	}
	b.WriteString("Offer:\n<<<\n" + text + "\n>>>")
	reply, apiErr := s.complete(ctx, "extract_offer", extractOfferSystem, b.String())
	if apiErr != nil {
		return nil, apiErr
	}
	var out api.ExtractedOffer
	if err := decodeJSON(reply, &out); err != nil {
		utils.Logger.Logger.Warnw("ai extract offer: unreadable reply", "error", err)
		return nil, apiError(http.StatusBadGateway, "AI provider error")
	}
	cleaned := cleanOffer(out, req)
	return &cleaned, nil
}

// cleanOffer keeps only values job-api accepts, so a model slip never rejects the offer.
func cleanOffer(o api.ExtractedOffer, req api.ExtractOfferRequest) api.ExtractedOffer {
	o.Title = clip(firstNonEmpty(o.Title, req.Title), 300)
	o.Company = clip(firstNonEmpty(o.Company, req.Company), 200)
	o.Location = clip(firstNonEmpty(o.Location, req.Location), 200)
	o.Description = strings.TrimSpace(o.Description)
	if o.StipendTND != nil && (*o.StipendTND < 0 || *o.StipendTND > 100000 || !stipendInTND(req.Text, *o.StipendTND)) {
		o.StipendTND = nil
	}
	if o.DurationMonths != nil && (*o.DurationMonths < 1 || *o.DurationMonths > 12) {
		o.DurationMonths = nil
	}
	if !slices.Contains([]string{"on_site", "hybrid", "remote"}, o.WorkMode) {
		o.WorkMode = ""
	}
	o.StartsOn, o.ClosesOn = day(o.StartsOn), day(o.ClosesOn)
	if !slices.Contains(offerTopics, o.Topic) {
		o.Topic = ""
	}
	skills := []string{}
	seen := map[string]bool{}
	for _, sk := range o.Skills {
		sk = strings.TrimSpace(sk)
		k := strings.ToLower(sk)
		if sk == "" || seen[k] || utf8.RuneCountInString(sk) > 50 {
			continue
		}
		seen[k] = true
		skills = append(skills, sk)
		if len(skills) == maxOfferSkills {
			break
		}
	}
	o.Skills = skills
	if e := strings.TrimSpace(o.ApplyEmail); e != "" {
		if a, err := mail.ParseAddress(e); err != nil || a.Address != e || len(e) > 254 {
			e = ""
		}
		o.ApplyEmail = e
	}
	return o
}

func firstNonEmpty(a, b string) string {
	if s := strings.TrimSpace(a); s != "" {
		return s
	}
	return strings.TrimSpace(b)
}

func clip(s string, n int) string {
	if utf8.RuneCountInString(s) <= n {
		return s
	}
	return string([]rune(s)[:n])
}

// day keeps a YYYY-MM-DD date, or "".
func day(s string) string {
	s = strings.TrimSpace(s)
	if _, err := time.Parse("2006-01-02", s); err != nil {
		return ""
	}
	return s
}

package services

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"strings"

	"9itchi-ai-api/models"
	"9itchi-ai-api/models/api"
	"9itchi-ai-api/utils"
)

// maxLogoArea is the share of the page (in 1000x1000 units) above which a box is not a logo but the page itself.
const maxLogoArea = 600000

// LocateLogo finds the company's own logo on the cover page of its PFE book. A box the model gives with no size, or
// covering more than 60% of the page, counts as not found.
func (s *aiService) LocateLogo(ctx context.Context, req api.LocateLogoRequest) (*api.LocateLogoResponse, *models.ApiError) {
	company := strings.TrimSpace(req.Company)
	if company == "" {
		return nil, apiError(http.StatusBadRequest, "company is empty")
	}
	img, bad := decodeImage(req.Image)
	if bad != nil {
		return nil, bad
	}
	reply, apiErr := s.completeImage(ctx, "locate_logo", locateLogoSystem, fmt.Sprintf("Company: %q\nThe attached picture is the first page of its PFE book.", company), img)
	if apiErr != nil {
		return nil, apiErr
	}
	var parsed struct {
		Found bool      `json:"found"`
		Box   []float64 `json:"box_2d"`
	}
	if err := decodeJSON(reply, &parsed); err != nil {
		utils.Logger.Logger.Warnw("ai locate logo: unreadable reply", "error", err)
		return nil, apiError(http.StatusBadGateway, "AI provider error")
	}
	box := logoBox(parsed.Box)
	if !parsed.Found || box == nil {
		return &api.LocateLogoResponse{Found: false}, nil
	}
	return &api.LocateLogoResponse{Found: true, Box: box}, nil
}

// logoBox turns Gemini's box_2d [ymin, xmin, ymax, xmax] into [x0, y0, x1, y1], rounded and clamped to 0..1000; nil when the
// box has no size or covers more than maxLogoArea.
func logoBox(b []float64) []int {
	if len(b) != 4 {
		return nil
	}
	y0, x0, y1, x1 := clamp1000(b[0]), clamp1000(b[1]), clamp1000(b[2]), clamp1000(b[3])
	if x1 <= x0 || y1 <= y0 || (x1-x0)*(y1-y0) > maxLogoArea {
		return nil
	}
	return []int{x0, y0, x1, y1}
}

func clamp1000(v float64) int {
	return int(math.Round(max(0, min(1000, v))))
}

// CheckLogo says whether the image is clearly the company's own logo or brand mark.
func (s *aiService) CheckLogo(ctx context.Context, req api.CheckLogoRequest) (*api.CheckLogoResponse, *models.ApiError) {
	company := strings.TrimSpace(req.Company)
	if company == "" {
		return nil, apiError(http.StatusBadRequest, "company is empty")
	}
	img, bad := decodeImage(req.Image)
	if bad != nil {
		return nil, bad
	}
	prompt := fmt.Sprintf("Company: %q\n", company)
	if domain := strings.TrimSpace(req.Domain); domain != "" {
		prompt += fmt.Sprintf("Website domain (a hint): %q\n", domain)
	}
	reply, apiErr := s.completeImage(ctx, "check_logo", checkLogoSystem, prompt+"Is the attached image this company's logo?", img)
	if apiErr != nil {
		return nil, apiErr
	}
	var parsed struct {
		Match bool `json:"match"`
	}
	if err := decodeJSON(reply, &parsed); err != nil {
		utils.Logger.Logger.Warnw("ai check logo: unreadable reply", "error", err)
		return nil, apiError(http.StatusBadGateway, "AI provider error")
	}
	return &api.CheckLogoResponse{Match: parsed.Match}, nil
}

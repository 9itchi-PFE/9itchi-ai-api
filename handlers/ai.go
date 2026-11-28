package handlers

import (
	"net/http"

	"9itchi-ai-api/models"
	"9itchi-ai-api/models/api"
	"9itchi-ai-api/services"

	"github.com/gin-gonic/gin"
)

// ParseResume: POST /ai/resume/parse (internal) raw text -> structured resume JSON.
func ParseResume(svc services.AiService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req api.ParseResumeRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			models.FormatError(c, &models.ApiError{Code: http.StatusBadRequest, Error: err})
			return
		}
		result, apiErr := svc.ParseResume(c.Request.Context(), req)
		if apiErr != nil {
			models.FormatError(c, apiErr)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}

// RewriteSection: POST /ai/resume/rewrite (user) improve wording of a section.
func RewriteSection(svc services.AiService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req api.RewriteSectionRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			models.FormatError(c, &models.ApiError{Code: http.StatusBadRequest, Error: err})
			return
		}
		result, apiErr := svc.RewriteSection(c.Request.Context(), c.GetString("user_id"), req)
		if apiErr != nil {
			models.FormatError(c, apiErr)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}

// ATSScore: POST /ai/resume/ats-score (internal) keyword/structure score.
func ATSScore(svc services.AiService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req api.ATSScoreRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			models.FormatError(c, &models.ApiError{Code: http.StatusBadRequest, Error: err})
			return
		}
		result, apiErr := svc.ATSScore(c.Request.Context(), req)
		if apiErr != nil {
			models.FormatError(c, apiErr)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}

// MatchJobs: POST /ai/jobs/match (internal) how well one CV fits one offer: score, strengths, gaps, advice.
func MatchJobs(svc services.AiService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req api.MatchJobsRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			models.FormatError(c, &models.ApiError{Code: http.StatusBadRequest, Error: err})
			return
		}
		result, apiErr := svc.MatchJobs(c.Request.Context(), req)
		if apiErr != nil {
			models.FormatError(c, apiErr)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}

// DraftEmail: POST /ai/emails/draft (user) personalised application email draft.
func DraftEmail(svc services.AiService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req api.DraftEmailRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			models.FormatError(c, &models.ApiError{Code: http.StatusBadRequest, Error: err})
			return
		}
		result, apiErr := svc.DraftEmail(c.Request.Context(), c.GetString("user_id"), req)
		if apiErr != nil {
			models.FormatError(c, apiErr)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}

// ExtractOffer: POST /ai/jobs/extract (internal) an offer page or LinkedIn post -> PFE offer fields.
func ExtractOffer(svc services.AiService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req api.ExtractOfferRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			models.FormatError(c, &models.ApiError{Code: http.StatusBadRequest, Error: err})
			return
		}
		result, apiErr := svc.ExtractOffer(c.Request.Context(), req)
		if apiErr != nil {
			models.FormatError(c, apiErr)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}

// ExtractBook: POST /ai/books/extract (internal) pages of a PFE book -> the book and the topics that start on them.
func ExtractBook(svc services.AiService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req api.ExtractBookRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			models.FormatError(c, &models.ApiError{Code: http.StatusBadRequest, Error: err})
			return
		}
		result, apiErr := svc.ExtractBook(c.Request.Context(), req)
		if apiErr != nil {
			models.FormatError(c, apiErr)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}

// LocateLogo: POST /ai/logos/locate (internal) the cover page of a PFE book -> the box around the company's logo.
func LocateLogo(svc services.AiService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req api.LocateLogoRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			models.FormatError(c, &models.ApiError{Code: http.StatusBadRequest, Error: err})
			return
		}
		result, apiErr := svc.LocateLogo(c.Request.Context(), req)
		if apiErr != nil {
			models.FormatError(c, apiErr)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}

// CheckLogo: POST /ai/logos/check (internal) whether an image is the company's logo.
func CheckLogo(svc services.AiService) gin.HandlerFunc {
	return func(c *gin.Context) {
		var req api.CheckLogoRequest
		if err := c.ShouldBindJSON(&req); err != nil {
			models.FormatError(c, &models.ApiError{Code: http.StatusBadRequest, Error: err})
			return
		}
		result, apiErr := svc.CheckLogo(c.Request.Context(), req)
		if apiErr != nil {
			models.FormatError(c, apiErr)
			return
		}
		c.JSON(http.StatusOK, result)
	}
}

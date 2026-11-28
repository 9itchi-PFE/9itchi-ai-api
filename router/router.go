package router

import (
	"9itchi-ai-api/handlers"
	"9itchi-ai-api/services"

	"github.com/gin-gonic/gin"
)

func InitializeRouter(services *services.Services) *gin.Engine {
	r := gin.New()
	r.Use(gin.Recovery())

	initializeMiddlewares(r)
	initializeRoutes(r, services)

	return r
}

func initializeRoutes(r *gin.Engine, services *services.Services) {
	// Health endpoints
	r.GET("/", handlers.GetHealth)
	r.GET("/health", handlers.GetHealth)

	// internal endpoints
	internalGroup := r.Group("/")
	internalGroup.Use(InternalAPIKeyMiddleware())
	{
		internalGroup.POST("/ai/resume/parse", handlers.ParseResume(services.Ai))
		// Rewrite and draft are counted against the student's plan by the service that asks for them
		// (resume-api, email-api): they are not open to students directly.
		internalGroup.POST("/ai/resume/rewrite", handlers.RewriteSection(services.Ai))
		internalGroup.POST("/ai/emails/draft", handlers.DraftEmail(services.Ai))
		internalGroup.POST("/ai/resume/ats-score", handlers.ATSScore(services.Ai))
		internalGroup.POST("/ai/jobs/match", handlers.MatchJobs(services.Ai))
		internalGroup.POST("/ai/jobs/extract", handlers.ExtractOffer(services.Ai))
		internalGroup.POST("/ai/books/extract", handlers.ExtractBook(services.Ai))
		internalGroup.POST("/ai/logos/locate", handlers.LocateLogo(services.Ai))
		internalGroup.POST("/ai/logos/check", handlers.CheckLogo(services.Ai))
		internalGroup.GET("/internal/health/ai", handlers.AIHealth(services.Ai))
	}

	// Fallback
	r.NoRoute(handlers.NoRoute)
}

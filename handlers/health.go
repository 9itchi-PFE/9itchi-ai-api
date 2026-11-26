package handlers

import (
	"net/http"

	"9itchi-ai-api/services"

	"github.com/gin-gonic/gin"
)

func GetHealth(c *gin.Context) {
	c.JSON(
		http.StatusOK,
		gin.H{"status": "UP"})
}

// AIHealth: GET /internal/health/ai (internal) how the AI providers answer lately, for the watch.
func AIHealth(svc services.AiService) gin.HandlerFunc {
	return func(c *gin.Context) { c.JSON(http.StatusOK, svc.Health()) }
}

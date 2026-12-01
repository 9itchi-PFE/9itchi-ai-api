package services

import (
	"testing"

	"9itchi-ai-api/models/api"

	"github.com/stretchr/testify/assert"
)

func TestCleanContentDropsListMarks(t *testing.T) {
	c := cleanContent(api.ResumeContent{
		Experience: []api.Experience{{Company: "Coachify", Description: []string{"- Conçu un pipeline", "• Développé une API", "– Réduit de 30 %", "-30 % de coûts", "  * - Testé", "-", "-Développé une API", "- -Testé"}}},
		Projects:   []api.Project{{Name: "P", Description: []string{"▪ Automatisé les tests"}}},
	})
	assert.Equal(t, []string{"Conçu un pipeline", "Développé une API", "Réduit de 30 %", "-30 % de coûts", "Testé", "Développé une API", "Testé"}, c.Experience[0].Description)
	assert.Equal(t, []string{"Automatisé les tests"}, c.Projects[0].Description)
}

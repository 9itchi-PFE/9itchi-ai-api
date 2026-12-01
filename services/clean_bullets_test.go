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

func TestNotUsersDropsUserCountsOnLinesWithoutUsers(t *testing.T) {
	sugs := []string{"Livré une app pour [NOMBRE] utilisateurs", "Réduit le temps de réponse de [NOMBRE] %", "Built for [NUMBER] users"}
	assert.Equal(t, []string{"Réduit le temps de réponse de [NOMBRE] %"}, notUsers("Développé une application mobile Flutter", sugs))
	assert.Equal(t, sugs, notUsers("Géré le support des utilisateurs", sugs), "a line about users keeps them")
	assert.Equal(t, sugs[:1], notUsers("Développé une app", sugs[:1]), "all count users: all kept")
}

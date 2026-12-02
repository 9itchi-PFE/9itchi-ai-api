package services

import (
	"testing"

	"9itchi-ai-api/models/api"

	"github.com/stretchr/testify/assert"
)

func TestRestoreSkillsFromTheSourceList(t *testing.T) {
	source := "COMPÉTENCES\n" +
		"- Outils : Docker, Git, Jenkins, SonarQube et Nexus\n" +
		"Langages : Python, Go\n" +
		"Langues : Arabe, Français, Anglais\n" +
		"EXPÉRIENCE\n" +
		"- Utilisé Docker, Git, Ansible\n" +
		"Conçu un pipeline avec Docker, Git, Terraform\n"
	c := api.ResumeContent{
		Skills:      []string{"Docker", "git", "Python"},
		SkillGroups: []api.SkillGroup{{Label: "Langages", Items: []string{"Python"}}, {Label: "Outils", Items: []string{"Docker", "Git"}}},
	}
	restoreSkills(&c, source)
	assert.Equal(t, []string{"Docker", "git", "Python", "Jenkins", "SonarQube", "Nexus"}, c.Skills,
		"missing items of a skill line come back in the CV's order, each once (case insensitive)")
	assert.Equal(t, []string{"Docker", "Git", "Jenkins", "SonarQube", "Nexus"}, c.SkillGroups[1].Items, "into the group that holds that line")
	assert.Equal(t, []string{"Python"}, c.SkillGroups[0].Items)

	c = api.ResumeContent{Skills: []string{"Docker"}}
	restoreSkills(&c, "Outils : Docker, Jenkins, Nexus")
	assert.Equal(t, []string{"Docker"}, c.Skills, "one anchor is not enough")

	c = api.ResumeContent{Skills: []string{"Docker", "Git"}}
	restoreSkills(&c, "")
	assert.Equal(t, []string{"Docker", "Git"}, c.Skills, "a picture has no source text")
}

func TestSkillLineItems(t *testing.T) {
	assert.Equal(t, []string{"React", "Base de données", "CI/CD"}, skillLineItems("Web: React, Base de données, CI/CD."))
	assert.Nil(t, skillLineItems("- Docker, Git, Ansible"), "a bullet without a label is an experience line")
	assert.Nil(t, skillLineItems("Docker, Git"), "two items are not a list")
	assert.Nil(t, skillLineItems("Développé une application de gestion hôtelière complète, testée, déployée"), "long items are prose")
	assert.Nil(t, skillLineItems("Docker pour le déploiement, Git, Jenkins"), "prose words")
}

func TestRestoreDatesNearTheEntry(t *testing.T) {
	source := "EXPÉRIENCE\n" +
		"Agence logicielle, Stagiaire DevOps\n" +
		"06/2025 — 08/2025 | Sfax\n" +
		"- Conçu un pipeline CI/CD\n" +
		"Acme, Développeur\n" +
		"2024 — Présent\n" +
		"FORMATION\n" +
		"École Nationale d'Ingénieurs de Sfax (ENIS)\n" +
		"Cycle ingénieur\n" +
		"sept. 2022 – juin 2027\n"
	c := api.ResumeContent{
		Experience: []api.Experience{
			{Company: "Agence logicielle", Start: "2025", End: "2025"},
			{Company: "Acme", Start: "2024", End: "Présent"},
			{Company: "Agence logicielle", Start: "2023", End: "2023"},
			{Company: "Autre", Start: "juin 2021", End: "2021"},
		},
		Education: []api.Education{{School: "École Nationale d'Ingénieurs de Sfax (ENIS)", Start: "2022", End: "2027"}},
	}
	restoreDates(&c, source)
	assert.Equal(t, "06/2025", c.Experience[0].Start)
	assert.Equal(t, "08/2025", c.Experience[0].End)
	assert.Equal(t, "2024", c.Experience[1].Start, "the CV prints no month: nothing to restore")
	assert.Equal(t, "2023", c.Experience[2].Start, "a date of another year is never taken")
	assert.Equal(t, "juin 2021", c.Experience[3].Start, "a date with its month stays as it is")
	assert.Equal(t, "sept. 2022", c.Education[0].Start, "French month names")
	assert.Equal(t, "juin 2027", c.Education[0].End)
}

func TestDropKindLabelLinesRule(t *testing.T) {
	c := api.ResumeContent{Experience: []api.Experience{{Company: "A", Description: []string{"Stage d'été :", "Conçu un pipeline"}}}}
	applyContentRules(&c, "")
	assert.Equal(t, []string{"Conçu un pipeline"}, c.Experience[0].Description)
	assert.Equal(t, "Stage d'été", c.Experience[0].Kind)
}

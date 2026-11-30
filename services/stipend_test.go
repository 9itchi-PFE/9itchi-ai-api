package services

import (
	"testing"

	"9itchi-ai-api/models/api"

	"github.com/stretchr/testify/assert"
)

func TestStipendInTND(t *testing.T) {
	cases := []struct {
		name   string
		text   string
		amount int
		want   bool
	}{
		{"euros after", "Gratification de stage : 1700 € par mois", 1700, false},
		{"euros with a space and nbsp", "gratification 1 700 € / mois", 1700, false},
		{"EUR word", "Indemnité : 600 EUR mensuels", 600, false},
		{"euro sign before", "Rémunération : € 900", 900, false},
		{"dinars", "Stage rémunéré 800 DT par mois", 800, true},
		{"TND before", "TND 1 200 net", 1200, true},
		{"dinars even when euros elsewhere", "31,8 Mds € de chiffre d'affaires. Gratification 1000 dinars", 1000, true},
		{"amount in both currencies", "1000 DT (soit 300 €) ; ou 1000 € pour Paris", 1000, true},
		{"no currency next to it", "gratification de 700 par mois", 700, true},
		{"amount the text never writes", "6 mois · Pré-embauche · Rémunéré", 300, false},
		{"part of a longer number", "17000 € de budget", 1700, false},
		{"unpaid", "non rémunéré", 0, true},
		{"no text", "", 1700, true},
	}
	for _, c := range cases {
		assert.Equal(t, c.want, stipendInTND(c.text, c.amount), c.name)
	}
}

func TestCleanBookDropsEuroStipends(t *testing.T) {
	euro, dinar := 1700, 800
	b := api.ExtractedBook{Topics: []api.ExtractedTopic{
		{Title: "Enrobés bas carbone", StipendTND: &euro},
		{Title: "Robot de mesure", StipendTND: &dinar},
	}}
	req := api.ExtractBookRequest{Pages: []api.BookPage{{Page: 1, Text: "Gratification de stage : 1700 € par mois"}, {Page: 2, Text: "Stage payé 800 DT"}}}
	out := cleanBook(b, req, map[int]bool{1: true, 2: true})
	assert.Nil(t, out.Topics[0].StipendTND, "a euro amount is not kept as dinars")
	assert.Equal(t, 800, *out.Topics[1].StipendTND)
}

func TestCleanOfferDropsEuroStipend(t *testing.T) {
	n := 1500
	out := cleanOffer(api.ExtractedOffer{Title: "Stage", StipendTND: &n}, api.ExtractOfferRequest{Text: "Gratification : 1500€ brut mensuel"})
	assert.Nil(t, out.StipendTND)
	n2 := 600
	out = cleanOffer(api.ExtractedOffer{Title: "Stage", StipendTND: &n2}, api.ExtractOfferRequest{Text: "600 DT par mois"})
	assert.Equal(t, 600, *out.StipendTND)
}

package services

import (
	"regexp"
	"strconv"
	"strings"
)

// currencyNear is a currency written right before or after an amount.
var (
	tndWord     = regexp.MustCompile(`^\s*(dt|tnd|dinars?|د\.?ت)\b`)
	foreignWord = regexp.MustCompile(`^\s*(€|eur\b|euros?\b|\$|usd\b|£|gbp\b|chf\b|cad\b|mad\b|dh\b|dhs\b)`)
	tndBefore   = regexp.MustCompile(`(dt|tnd|dinars?)\s*$`)
	foreignPre  = regexp.MustCompile(`(€|eur|euros?|\$|usd|£|gbp)\s*$`)
)

// stipendInTND says whether a monthly amount the model gave as dinars can be one. It is false when the text never
// writes that amount (the model made it up from « Rémunéré »), or writes it in another currency and never in dinars
// (« 1700 € par mois »): the model is asked to convert only amounts given in TND or DT. An amount the text writes
// without a currency is kept.
func stipendInTND(text string, amount int) bool {
	if amount <= 0 || text == "" {
		return true
	}
	t := strings.ToLower(strings.NewReplacer(" ", " ", " ", " ").Replace(text))
	foreign, tnd, found := false, false, false
	for _, m := range amountPattern(amount).FindAllStringSubmatchIndex(t, -1) {
		found = true
		start, end := m[2], m[3] // the amount itself, without the characters around it
		before, after := t[max(0, start-12):start], t[end:min(len(t), end+16)]
		switch {
		case tndWord.MatchString(after) || tndBefore.MatchString(before):
			tnd = true
		case foreignWord.MatchString(after) || foreignPre.MatchString(before):
			foreign = true
		}
	}
	return tnd || (found && !foreign)
}

// amountPattern matches amount as a whole number, with or without a thousands separator (1700, 1 700, 1.700, 1,700),
// optionally with decimals, never inside a longer number.
func amountPattern(amount int) *regexp.Regexp {
	digits := strconv.Itoa(amount)
	var b strings.Builder
	for i, d := range digits {
		if i > 0 && (len(digits)-i)%3 == 0 {
			b.WriteString(`[ .,']?`)
		}
		b.WriteRune(d)
	}
	return regexp.MustCompile(`(?:^|[^\d.,])(` + b.String() + `(?:[.,]\d{1,2})?)(?:[^\d]|$)`)
}

package services

import (
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"9itchi-ai-api/models/api"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// foldText lowercases, removes accents and collapses spaces, so "Développé  en  Réact" and "developpe en react" compare equal.
func foldText(s string) string {
	chain := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	s, _, _ = transform.String(chain, strings.ToLower(s))
	return strings.Join(strings.Fields(s), " ")
}

// cleanKeywords fits the model's keywords into limits: trimmed, no blank, none over MaxKeywordLen runes, each once
// (case and accent insensitive), at most MaxKeywords, in the order given.
func cleanKeywords(in []string) []string {
	out := []string{}
	seen := map[string]bool{}
	for _, k := range in {
		k = strings.Join(strings.Fields(k), " ")
		key := foldText(k)
		if key == "" || utf8.RuneCountInString(k) > api.MaxKeywordLen || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, k)
		if len(out) == api.MaxKeywords {
			break
		}
	}
	return out
}

// latinTerm is true when every letter of the term is Latin, so word boundaries mean something.
func latinTerm(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) && !unicode.Is(unicode.Latin, r) {
			return false
		}
	}
	return true
}

// termMatches says whether the folded term appears in the folded text as a whole term. Boundaries are the start or
// end of the text or any character that is not a letter or digit (so "C++", "C#", ".NET" and "Node.js" work where \b
// fails); after the term, "+" and "#" also count as part of a word so that "C" does not match "C++" or "C#". A single word also matches with a trailing plural s or x. Terms in other scripts (Arabic) match as a substring.
func termMatches(text, term string) bool {
	if term == "" {
		return false
	}
	if !latinTerm(term) {
		return strings.Contains(text, term)
	}
	forms := []string{term}
	if !strings.Contains(term, " ") && utf8.RuneCountInString(term) > 3 && (strings.HasSuffix(term, "s") || strings.HasSuffix(term, "x")) {
		forms = append(forms, term[:len(term)-1])
	}
	for _, f := range forms {
		suffix := ""
		if !strings.Contains(f, " ") {
			suffix = "[sx]?"
		}
		re, err := regexp.Compile(`(?:^|[^\p{L}\p{N}])` + regexp.QuoteMeta(f) + suffix + `(?:$|[^\p{L}\p{N}+#])`)
		if err == nil && re.MatchString(text) {
			return true
		}
	}
	return false
}

// matchKeywords splits the offer's keywords into those the candidate text mentions and those it does not, both in
// the order of the offer, and gives the coverage (matched / total, 0 to 100; 0 without keywords).
func matchKeywords(keywords []string, candidate string) (api.MatchKeywords, int) {
	out := api.MatchKeywords{Matched: []string{}, Missing: []string{}}
	text := foldText(candidate)
	for _, k := range keywords {
		if termMatches(text, foldText(k)) {
			out.Matched = append(out.Matched, k)
		} else {
			out.Missing = append(out.Missing, k)
		}
	}
	if len(keywords) == 0 {
		return out, 0
	}
	return out, len(out.Matched) * 100 / len(keywords)
}

var numberRe = regexp.MustCompile(`\p{Nd}+(?:[.,]\p{Nd}+)*`)

// digitSequence turns "12,5" or "١٢" into its ASCII digits "125" "12" so formats compare equal.
func digitSequence(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= '0' && r <= '9':
			b.WriteRune(r)
		case r >= 0x0660 && r <= 0x0669:
			b.WriteRune('0' + r - 0x0660)
		case r >= 0x06F0 && r <= 0x06F9:
			b.WriteRune('0' + r - 0x06F0)
		}
	}
	return b.String()
}

func numbersIn(s string) map[string]bool {
	out := map[string]bool{}
	for _, m := range numberRe.FindAllString(s, -1) {
		if d := digitSequence(m); d != "" {
			out[d] = true
		}
	}
	return out
}

// rewriteWarnings checks the suggestions against the original text and flags, without blocking: "new_numbers" when
// a suggestion holds a number the original does not, "too_long" when one has more than 1.8 times the original's
// words (original of 5 words or more). Always a non-nil slice.
func rewriteWarnings(original string, suggestions []string) []string {
	out := []string{}
	known := numbersIn(original)
	origWords := len(strings.Fields(original))
	newNumbers, tooLong := false, false
	for _, s := range suggestions {
		for n := range numbersIn(s) {
			if !known[n] {
				newNumbers = true
			}
		}
		if origWords >= 5 && float64(len(strings.Fields(s))) > 1.8*float64(origWords) {
			tooLong = true
		}
	}
	if newNumbers {
		out = append(out, api.WarnNewNumbers)
	}
	if tooLong {
		out = append(out, api.WarnTooLong)
	}
	return out
}

// figureRe is what the CV check (resume-api rule quantified_results) counts as a figure in a line.
var figureRe = regexp.MustCompile(`\d|\[NOMBRE\]|\[NUMBER\]`)

// keepingFigures keeps the suggestions that still hold every number of the original (a model may spell "99%" out
// or drop it), in order; none does: all are kept, the caller decides.
func keepingFigures(original string, suggestions []string) []string {
	known := numbersIn(original)
	var kept []string
	for _, s := range suggestions {
		have := numbersIn(s)
		all := true
		for n := range known {
			if !have[n] {
				all = false
				break
			}
		}
		if all {
			kept = append(kept, s)
		}
	}
	if len(kept) == 0 {
		return suggestions
	}
	return kept
}

// usersRe finds a count of people in a line (users, clients, visitors, subscribers), fr/en/ar.
var usersRe = regexp.MustCompile(`(?i)(utilisateur|\busers?\b|\bclients?\b|visiteur|\bvisitors?\b|abonn|\bsubscribers?\b|مستخدم)`)

// notUsers drops the suggestions that count users when the line itself never speaks of people: the model falls back on
// "pour [NOMBRE] utilisateurs" for any app line. All of them do: all are kept.
func notUsers(text string, suggestions []string) []string {
	if usersRe.MatchString(text) {
		return suggestions
	}
	var kept []string
	for _, s := range suggestions {
		if !usersRe.MatchString(s) {
			kept = append(kept, s)
		}
	}
	if len(kept) == 0 {
		return suggestions
	}
	return kept
}

// withFigure keeps the suggestions that show a figure, in order; none does: all are kept, the caller decides.
func withFigure(suggestions []string) []string {
	var with []string
	for _, s := range suggestions {
		if figureRe.MatchString(s) {
			with = append(with, s)
		}
	}
	if len(with) == 0 {
		return suggestions
	}
	return with
}

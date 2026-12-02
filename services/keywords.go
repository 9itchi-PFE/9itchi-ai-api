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
	// CVs pasted from PDFs write "dʼune" or "d’une", models answer "d'une": one apostrophe, so the texts compare equal.
	s = apostrophes.Replace(s)
	return strings.Join(strings.Fields(s), " ")
}

var apostrophes = strings.NewReplacer("ʼ", "'", "’", "'", "‘", "'", "`", "'", "´", "'")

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

// inPlaceGoals edit the line where it stands and keep its opening verb: no "different verb" rule, no verbs to
// avoid. Only a free rewrite and the verb goal reshape the opening.
var inPlaceGoals = map[string]bool{api.GoalQuantify: true, api.GoalNumbers: true, api.GoalPerson: true, api.GoalShorten: true}

// keepsContentGoals must keep everything the line says (shorten drops details by design, a free rewrite may too).
var keepsContentGoals = map[string]bool{api.GoalQuantify: true, api.GoalNumbers: true, api.GoalPerson: true, api.GoalVerb: true}

// keepsVerbGoals keep the line's opening verb (no_first_person must drop "J'ai", the verb goal chooses a verb).
var keepsVerbGoals = map[string]bool{api.GoalQuantify: true, api.GoalNumbers: true, api.GoalShorten: true}

// openingWord is the first word of a line, folded ("Conçu" -> "concu"), "" when there is none.
func openingWord(s string) string {
	folded, _, _ := transform.String(stripMarks, strings.ToLower(s))
	words := strings.FieldsFunc(folded, func(r rune) bool { return !unicode.IsLetter(r) })
	if len(words) == 0 {
		return ""
	}
	return words[0]
}

// keepingOpening keeps, in order, the suggestions that open with the original's verb: a rule that adds a figure,
// fixes a number or shortens the line does not swap "Conçu" for "Généré". None does: all are kept.
func keepingOpening(original string, suggestions []string) []string {
	verb := openingWord(original)
	if verb == "" {
		return suggestions
	}
	var kept []string
	for _, s := range suggestions {
		if openingWord(s) == verb {
			kept = append(kept, s)
		}
	}
	if len(kept) == 0 {
		return suggestions
	}
	return kept
}

// maxGluedTail is how many words a quantify suggestion may only append to the unchanged original before it counts as
// a figure glued to the last noun ("… vente de voitures en [NOMBRE] min").
const maxGluedTail = 6

// gluedOpeners start a tail that binds a duration, a part or a quality to the noun before it ("une application … en
// [NOMBRE] min", "… avec [NOMBRE] étapes"), not to the work. A scale tail ("pour [NOMBRE] terminaux", "sur [NOMBRE]
// serveurs", "for [NUMBER] users") reads right and is not listed.
var gluedOpeners = map[string]bool{"en": true, "avec": true, "de": true, "dans": true, "in": true, "with": true,
	"within": true, "of": true}

// notGlued keeps, in order, the quantify suggestions that do more than append a short tail opened by a gluedOpeners
// word to the unchanged line: that tail measures the line's last noun. A result clause after a comma is not glued.
// None passes: all are kept. It runs last, as a preference among suggestions that keep the line.
func notGlued(original string, suggestions []string) []string {
	base := strings.TrimRight(foldText(original), " .;!")
	var kept []string
	for _, s := range suggestions {
		f := strings.TrimRight(foldText(s), " .;!")
		tail := strings.Fields(strings.TrimPrefix(f, base))
		glued := strings.HasPrefix(f, base) && len(tail) > 0 && len(tail) <= maxGluedTail && gluedOpeners[tail[0]]
		if !glued {
			kept = append(kept, s)
		}
	}
	if len(kept) == 0 {
		return suggestions
	}
	return kept
}

// maxBulletRunes is the CV check's longest line (resume-api core.MaxBulletRunes, rule short_bullets): the client
// refuses a suggestion over it, since applying it would raise that rule.
const maxBulletRunes = 200

// fitting keeps, in order, the suggestions of at most maxBulletRunes characters; none fits: nil, so the caller can
// ask again.
func fitting(suggestions []string) []string {
	var kept []string
	for _, s := range suggestions {
		if utf8.RuneCountInString(strings.TrimSpace(s)) <= maxBulletRunes {
			kept = append(kept, s)
		}
	}
	return kept
}

// minContentKept is the share of the original's content words a suggestion must keep to count as the same line.
const minContentKept = 0.8

// contentFiller are words of 4 letters or more that carry no fact of the line (folded, no accents).
var contentFiller = map[string]bool{"avec": true, "pour": true, "dans": true, "sans": true, "leur": true, "leurs": true,
	"cette": true, "entre": true, "ainsi": true, "aussi": true, "plus": true, "tres": true, "with": true, "from": true,
	"into": true, "that": true, "this": true, "their": true, "also": true, "very": true, "nombre": true, "number": true}

// contentWords are the stems of the words that carry a line's facts (actions, tools, objects): folded, 4 letters or
// more, filler out, cut to 6 letters so "configuré" matches "configurés" and "deploy" "deployment".
func contentWords(s string) map[string]bool {
	folded, _, _ := transform.String(stripMarks, strings.ToLower(s))
	out := map[string]bool{}
	for _, w := range strings.FieldsFunc(folded, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		if r := []rune(w); len(r) >= 4 && !contentFiller[w] {
			out[string(r[:min(len(r), 6)])] = true
		}
	}
	return out
}

// contentKept is the share of the original's content words found in a suggestion.
func contentKept(original map[string]bool, suggestion string) float64 {
	have := contentWords(suggestion)
	kept := 0
	for w := range original {
		if have[w] {
			kept++
		}
	}
	return float64(kept) / float64(len(original))
}

// keepingContent keeps, in order, the suggestions that still say what the original says (at least minContentKept of
// its content words): an in-place edit adds a figure or fixes a word, it never rebuilds the line around one clause
// and drops its tools. None does: only the one that keeps the most. A line of fewer than three content words is
// not checked.
func keepingContent(original string, suggestions []string) []string {
	words := contentWords(original)
	if len(words) < 3 {
		return suggestions
	}
	var kept []string
	best, bestShare := "", -1.0
	for _, s := range suggestions {
		share := contentKept(words, s)
		if share >= minContentKept {
			kept = append(kept, s)
		}
		if share > bestShare {
			best, bestShare = s, share
		}
	}
	if len(kept) == 0 {
		return []string{best}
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

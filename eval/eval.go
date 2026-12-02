// Package eval measures the quality of the AI on a set of cases: the match score, the letters and follow-ups, the
// CV parse and the reading of PFE books. Each case says what a good answer must do; the checks are plain code, so
// the same answer always gets the same verdict. Cases with real CVs stay in cases/private (gitignored).
package eval

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode"

	"9itchi-ai-api/models/api"
	"9itchi-ai-api/services"
)

// Case is one question to the AI and what its answer must do. Op is match, draft, follow_up, parse or book; Input is
// the request of that operation as the API takes it.
type Case struct {
	ID     string          `json:"id"`
	Op     string          `json:"op"`
	Note   string          `json:"note"`
	Input  json.RawMessage `json:"input"`
	Expect Expect          `json:"expect"`
}

// Expect lists what is checked; an empty field checks nothing.
type Expect struct {
	// match
	Levels          []string `json:"levels"`
	MinScore        *int     `json:"min_score"`
	MaxScore        *int     `json:"max_score"`
	KeywordsMatched []string `json:"keywords_matched"`
	// draft, follow_up
	Language string   `json:"language"`
	Words    []int    `json:"words"` // [min, max]
	Mentions []string `json:"mentions"`
	Absent   []string `json:"absent"` // words that must not appear (a pasted goal, a wrong company)
	// parse
	Name           string   `json:"name"`
	Email          string   `json:"email"`
	SkillsInclude  []string `json:"skills_include"`
	BulletsExclude []string `json:"bullets_exclude"` // text no experience or project bullet may contain (a label line)
	// book
	Company string   `json:"company"`
	Refs    []string `json:"refs"`
}

// Result is the verdict of one case: the checks that failed (none: passed) and what the answer looked like.
type Result struct {
	ID       string
	Op       string
	Failures []string
	Summary  string
}

func (r Result) Passed() bool { return len(r.Failures) == 0 }

// Load reads every *.json file of the directories given (a file holds one case or a list of cases), sorted by id.
func Load(dirs ...string) ([]Case, error) {
	var out []Case
	for _, dir := range dirs {
		files, _ := filepath.Glob(filepath.Join(dir, "*.json"))
		for _, f := range files {
			raw, err := os.ReadFile(f)
			if err != nil {
				return nil, err
			}
			var list []Case
			if err := json.Unmarshal(raw, &list); err != nil {
				var one Case
				if err2 := json.Unmarshal(raw, &one); err2 != nil {
					return nil, fmt.Errorf("%s: %w", f, err)
				}
				list = []Case{one}
			}
			out = append(out, list...)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

// Run asks the AI every case, one after the other, and checks the answers.
func Run(ctx context.Context, svc services.AiService, cases []Case) []Result {
	out := make([]Result, 0, len(cases))
	for _, c := range cases {
		out = append(out, runOne(ctx, svc, c))
	}
	return out
}

func runOne(ctx context.Context, svc services.AiService, c Case) Result {
	r := Result{ID: c.ID, Op: c.Op}
	fail := func(format string, a ...any) { r.Failures = append(r.Failures, fmt.Sprintf(format, a...)) }
	switch c.Op {
	case "match":
		var in api.MatchJobsRequest
		if err := json.Unmarshal(c.Input, &in); err != nil {
			fail("bad input: %v", err)
			return r
		}
		res, apiErr := svc.MatchJobs(ctx, in)
		if apiErr != nil {
			fail("error %d: %v", apiErr.Code, apiErr.Error)
			return r
		}
		r.Failures = append(r.Failures, CheckMatch(res, c.Expect)...)
		r.Summary = fmt.Sprintf("score %d (%s), matched %v", res.Score, res.Level, res.Keywords.Matched)
	case "draft", "follow_up":
		var in api.DraftEmailRequest
		if err := json.Unmarshal(c.Input, &in); err != nil {
			fail("bad input: %v", err)
			return r
		}
		if c.Op == "follow_up" {
			in.Kind = "follow_up"
		}
		res, apiErr := svc.DraftEmail(ctx, "eval", in)
		if apiErr != nil {
			fail("error %d: %v", apiErr.Code, apiErr.Error)
			return r
		}
		d := res.(*api.DraftEmailResponse)
		source := strings.Join([]string{in.JobTitle, in.Company, in.JobDescription, in.CandidateSummary, in.Goal, in.PreviousEmail}, "\n")
		r.Failures = append(r.Failures, CheckLetter(d.Subject, d.Body, source, c.Expect)...)
		r.Summary = fmt.Sprintf("%d words · %s", Words(d.Body), d.Subject)
	case "parse":
		var in api.ParseResumeRequest
		if err := json.Unmarshal(c.Input, &in); err != nil {
			fail("bad input: %v", err)
			return r
		}
		res, apiErr := svc.ParseResume(ctx, in)
		if apiErr != nil {
			fail("error %d: %v", apiErr.Code, apiErr.Error)
			return r
		}
		r.Failures = append(r.Failures, CheckParse(res, c.Expect)...)
		r.Summary = fmt.Sprintf("%d skills, %d experiences, language %s", len(res.Content.Skills), len(res.Content.Experience), res.Language)
	case "book":
		var in api.ExtractBookRequest
		if err := json.Unmarshal(c.Input, &in); err != nil {
			fail("bad input: %v", err)
			return r
		}
		res, apiErr := svc.ExtractBook(ctx, in)
		if apiErr != nil {
			fail("error %d: %v", apiErr.Code, apiErr.Error)
			return r
		}
		r.Failures = append(r.Failures, CheckBook(res, in, c.Expect)...)
		r.Summary = fmt.Sprintf("%s: %d topics", res.Company, len(res.Topics))
	default:
		fail("unknown op %q", c.Op)
	}
	return r
}

// CheckMatch: the level is one of those expected, the score in its range, the keywords expected are found.
func CheckMatch(res *api.MatchJobsResponse, e Expect) []string {
	var f []string
	if len(e.Levels) > 0 && !contains(e.Levels, res.Level) {
		f = append(f, fmt.Sprintf("level %s, expected %s (score %d)", res.Level, strings.Join(e.Levels, " or "), res.Score))
	}
	if e.MinScore != nil && res.Score < *e.MinScore {
		f = append(f, fmt.Sprintf("score %d below %d", res.Score, *e.MinScore))
	}
	if e.MaxScore != nil && res.Score > *e.MaxScore {
		f = append(f, fmt.Sprintf("score %d above %d", res.Score, *e.MaxScore))
	}
	for _, k := range e.KeywordsMatched {
		if !containsFold(res.Keywords.Matched, k) {
			f = append(f, fmt.Sprintf("keyword %q not matched", k))
		}
	}
	return f
}

var (
	digitsRe      = regexp.MustCompile(`\d+`)
	placeholderRe = regexp.MustCompile(`\[[^\]]{1,30}\]`)
	markdownRe    = regexp.MustCompile(`(\*\*|^#|\n#|^- |\n- )`)
)

// CheckLetter: the language, the length, the names it must carry, no placeholder but [NOM], no markdown, no number
// that is not in what the AI was given (an invented figure), nothing from the absent list.
func CheckLetter(subject, body, source string, e Expect) []string {
	var f []string
	if strings.TrimSpace(subject) == "" || strings.TrimSpace(body) == "" {
		return []string{"empty subject or body"}
	}
	if e.Language != "" {
		if got := Language(body); got != e.Language {
			f = append(f, fmt.Sprintf("written in %s, expected %s", got, e.Language))
		}
	}
	if len(e.Words) == 2 {
		if n := Words(body); n < e.Words[0] || n > e.Words[1] {
			f = append(f, fmt.Sprintf("%d words, expected %d to %d", n, e.Words[0], e.Words[1]))
		}
	}
	text := subject + "\n" + body
	for _, m := range e.Mentions {
		if !strings.Contains(fold(text), fold(m)) {
			f = append(f, fmt.Sprintf("does not mention %q", m))
		}
	}
	for _, a := range e.Absent {
		if strings.Contains(fold(text), fold(a)) {
			f = append(f, fmt.Sprintf("contains %q", a))
		}
	}
	for _, p := range placeholderRe.FindAllString(body, -1) {
		if p != "[NOM]" {
			f = append(f, fmt.Sprintf("placeholder %s", p))
		}
	}
	if markdownRe.MatchString(body) {
		f = append(f, "markdown in a plain-text email")
	}
	for _, n := range digitsRe.FindAllString(body, -1) {
		if !strings.Contains(source, n) {
			f = append(f, fmt.Sprintf("number %s is not in the CV, the offer or the first email", n))
		}
	}
	return f
}

// CheckParse: the name and email are read as they are, the skills expected are there.
func CheckParse(res *api.ParseResumeResponse, e Expect) []string {
	var f []string
	if e.Name != "" && fold(res.Content.Contact.Name) != fold(e.Name) {
		f = append(f, fmt.Sprintf("name %q, expected %q", res.Content.Contact.Name, e.Name))
	}
	if e.Email != "" && !strings.EqualFold(res.Content.Contact.Email, e.Email) {
		f = append(f, fmt.Sprintf("email %q, expected %q", res.Content.Contact.Email, e.Email))
	}
	skills := append([]string{}, res.Content.Skills...)
	for _, g := range res.Content.SkillGroups {
		skills = append(skills, g.Items...)
	}
	for _, s := range e.SkillsInclude {
		if !containsFold(skills, s) {
			f = append(f, fmt.Sprintf("skill %q missing", s))
		}
	}
	var bullets []string
	for _, x := range res.Content.Experience {
		bullets = append(bullets, x.Description...)
	}
	for _, p := range res.Content.Projects {
		bullets = append(bullets, p.Description...)
	}
	for _, s := range e.BulletsExclude {
		for _, b := range bullets {
			if strings.Contains(fold(b), fold(s)) {
				f = append(f, fmt.Sprintf("bullet %q contains %q", b, s))
			}
		}
	}
	return f
}

// CheckBook: the company, every topic expected (by its reference), and every page given is one of the pages read.
func CheckBook(res *api.ExtractedBook, in api.ExtractBookRequest, e Expect) []string {
	var f []string
	if e.Company != "" && !strings.Contains(fold(res.Company), fold(e.Company)) {
		f = append(f, fmt.Sprintf("company %q, expected %q", res.Company, e.Company))
	}
	refs := make([]string, 0, len(res.Topics))
	for _, t := range res.Topics {
		refs = append(refs, t.Ref)
	}
	for _, r := range e.Refs {
		if !containsFold(refs, r) {
			f = append(f, fmt.Sprintf("topic %s missing", r))
		}
	}
	pages := map[int]bool{}
	for _, p := range in.Pages {
		pages[p.Page] = true
	}
	for _, t := range res.Topics {
		if t.Page != nil && !pages[*t.Page] {
			f = append(f, fmt.Sprintf("topic %s on page %d, which was not read", t.Ref, *t.Page))
		}
	}
	return f
}

// Words counts the words of a text.
func Words(s string) int { return len(strings.Fields(s)) }

var (
	frWords = []string{"je", "vous", "le", "la", "les", "et", "pour", "votre", "mon", "suis"}
	enWords = []string{"i", "you", "the", "and", "for", "your", "my", "am", "to"}
)

// Language guesses fr, en or ar from the script and the most common words.
func Language(s string) string {
	letters, arabic := 0, 0
	for _, r := range s {
		if unicode.IsLetter(r) {
			letters++
			if unicode.Is(unicode.Arabic, r) {
				arabic++
			}
		}
	}
	if letters > 0 && arabic*2 > letters {
		return "ar"
	}
	fr, en := 0, 0
	for _, w := range strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) }) {
		if contains(frWords, w) {
			fr++
		}
		if contains(enWords, w) {
			en++
		}
	}
	if fr >= en {
		return "fr"
	}
	return "en"
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}

func containsFold(list []string, s string) bool {
	for _, x := range list {
		if fold(x) == fold(s) {
			return true
		}
	}
	return false
}

// fold lowers a text and drops its accents, for comparisons.
func fold(s string) string {
	r := strings.NewReplacer("é", "e", "è", "e", "ê", "e", "à", "a", "â", "a", "î", "i", "ô", "o", "û", "u", "ù", "u", "ç", "c", "’", "'")
	return r.Replace(strings.ToLower(strings.TrimSpace(s)))
}

// Report writes the results as a Markdown table, then the pass rate by operation.
func Report(results []Result) string {
	var b strings.Builder
	b.WriteString("| Case | Op | Verdict | Answer | What failed |\n| --- | --- | --- | --- | --- |\n")
	type tally struct{ pass, all int }
	by := map[string]*tally{}
	for _, r := range results {
		t := by[r.Op]
		if t == nil {
			t = &tally{}
			by[r.Op] = t
		}
		t.all++
		verdict := "❌"
		if r.Passed() {
			verdict, t.pass = "✅", t.pass+1
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s | %s |\n", r.ID, r.Op, verdict, escape(r.Summary), escape(strings.Join(r.Failures, "; ")))
	}
	ops := make([]string, 0, len(by))
	for op := range by {
		ops = append(ops, op)
	}
	sort.Strings(ops)
	b.WriteString("\n")
	for _, op := range ops {
		fmt.Fprintf(&b, "- %s: %d/%d\n", op, by[op].pass, by[op].all)
	}
	return b.String()
}

func escape(s string) string { return strings.ReplaceAll(strings.ReplaceAll(s, "|", "\\|"), "\n", " ") }

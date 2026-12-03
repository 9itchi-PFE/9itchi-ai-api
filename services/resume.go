package services

import (
	"regexp"
	"slices"
	"strings"
	"unicode"

	"9itchi-ai-api/models/api"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

// truncate cuts s to at most n runes.
func truncate(s string, n int) string {
	s = strings.TrimSpace(s)
	if r := []rune(s); len(r) > n {
		return strings.TrimSpace(string(r[:n]))
	}
	return s
}

// cleanList trims, drops blanks and caps the list and each item.
func cleanList(in []string, maxItems, maxLen int) []string {
	out := []string{}
	for _, v := range in {
		if v = truncate(v, maxLen); v != "" {
			out = append(out, v)
		}
		if len(out) == maxItems {
			break
		}
	}
	return out
}

// bulletMark is a list marker copied from the CV at the start of a line: the template draws its own, so a kept one
// shows twice ("- - Conçu"). A dash or star counts only when a space follows, so "-30 %" stays.
var bulletMark = regexp.MustCompile(`^\s*(?:[•·▪●◦‣■□►▶➢➤✓✔]\s*|[-–—*](?:\s+|$))+`)

// gluedMark is a dash read from a PDF without its space ("-Développé", a 9itchi export): a letter follows, never a figure.
var gluedMark = regexp.MustCompile(`^[-–—*](\p{L})`)

// cleanBullets is cleanList for description lines, without the list markers the CV printed.
func cleanBullets(in []string, maxItems, maxLen int) []string {
	out := make([]string, 0, len(in))
	for _, v := range in {
		out = append(out, gluedMark.ReplaceAllString(bulletMark.ReplaceAllString(v, ""), "$1"))
	}
	return cleanList(out, maxItems, maxLen)
}

// cleanExtraEntries fits the dated items of an extra section into resume-api's limits; an entry without a title is dropped.
func cleanExtraEntries(in []api.ExtraEntry) []api.ExtraEntry {
	var out []api.ExtraEntry
	for _, e := range in {
		e = api.ExtraEntry{
			Title: truncate(e.Title, 200), Subtitle: truncate(e.Subtitle, 200), Location: truncate(e.Location, 200),
			Start: truncate(e.Start, 30), End: truncate(e.End, 30), Description: cleanBullets(e.Description, 30, 1000),
		}
		if e.Title != "" {
			out = append(out, e)
		}
		if len(out) == 30 {
			break
		}
	}
	return out
}

// cleanContent fits a model reply into resume-api's limits so it can be stored as is.
func cleanContent(c api.ResumeContent) api.ResumeContent {
	out := api.ResumeContent{
		Contact: api.Contact{
			Name:     truncate(c.Contact.Name, 200),
			Headline: truncate(c.Contact.Headline, 200),
			Email:    truncate(c.Contact.Email, 200),
			Phone:    truncate(c.Contact.Phone, 50),
			Location: truncate(c.Contact.Location, 200),
			Links:    cleanList(c.Contact.Links, 20, 300),
		},
		Summary:        truncate(c.Summary, 5000),
		Experience:     []api.Experience{},
		Education:      []api.Education{},
		Projects:       []api.Project{},
		Skills:         cleanList(c.Skills, 100, 100),
		SkillGroups:    []api.SkillGroup{},
		Languages:      cleanList(c.Languages, 30, 100),
		Certifications: []api.Certification{},
		Extra:          []api.ExtraSection{},
	}
	for _, e := range c.Experience {
		e = api.Experience{
			Company: truncate(e.Company, 200), Title: truncate(e.Title, 200),
			Kind: truncate(e.Kind, 100), Location: truncate(e.Location, 200),
			Start: truncate(e.Start, 30), End: truncate(e.End, 30),
			Description: cleanBullets(e.Description, 30, 1000),
		}
		if strings.EqualFold(strings.TrimSpace(e.Kind), strings.TrimSpace(e.Title)) {
			e.Kind = "" // the model sometimes copies the job title into the contract type
		}
		if e.Company != "" || e.Title != "" || len(e.Description) > 0 {
			out.Experience = append(out.Experience, e)
		}
		if len(out.Experience) == 50 {
			break
		}
	}
	for _, e := range c.Education {
		e = api.Education{School: truncate(e.School, 200), Degree: truncate(e.Degree, 200), Location: truncate(e.Location, 200),
			Start: truncate(e.Start, 30), End: truncate(e.End, 30)}
		if e.School != "" || e.Degree != "" {
			out.Education = append(out.Education, e)
		}
		if len(out.Education) == 30 {
			break
		}
	}
	for _, p := range c.Projects {
		p = api.Project{Name: truncate(p.Name, 200), Tech: truncate(p.Tech, 200), Year: truncate(p.Year, 30),
			Start: truncate(p.Start, 30), End: truncate(p.End, 30), Description: cleanBullets(p.Description, 30, 1000)}
		if p.Name != "" || len(p.Description) > 0 {
			out.Projects = append(out.Projects, p)
		}
		if len(out.Projects) == 30 {
			break
		}
	}
	for _, g := range c.SkillGroups {
		g = api.SkillGroup{Label: truncate(g.Label, 100), Items: cleanList(g.Items, 50, 100)}
		if len(g.Items) > 0 {
			out.SkillGroups = append(out.SkillGroups, g)
		}
		if len(out.SkillGroups) == 10 {
			break
		}
	}
	for _, x := range c.Extra {
		x = api.ExtraSection{Title: truncate(x.Title, 100), Items: cleanList(x.Items, 30, 1000), Entries: cleanExtraEntries(x.Entries)}
		if x.Title != "" && (len(x.Items) > 0 || len(x.Entries) > 0) {
			out.Extra = append(out.Extra, x)
		}
		if len(out.Extra) == 10 {
			break
		}
	}
	for _, ce := range c.Certifications {
		ce = api.Certification{Name: truncate(ce.Name, 200), Issuer: truncate(ce.Issuer, 200), Year: truncate(ce.Year, 30)}
		if ce.Name != "" {
			out.Certifications = append(out.Certifications, ce)
		}
		if len(out.Certifications) == 30 {
			break
		}
	}
	return out
}

// kindWords are the contract types a CV writes as a label above an entry's bullets ("Stage d'été :").
var kindWords = []string{"stage d'ete", "stage pfe", "stage de fin d'etudes", "stage d'initiation", "stage ouvrier",
	"stage de perfectionnement", "stage", "pfe", "summer internship", "internship", "alternance", "freelance", "cdi", "cdd", "civp"}

// normKind lowercases, removes accents and unifies apostrophes (PDFs often give "ʼ" or "’").
func normKind(s string) string {
	n, _, _ := transform.String(stripMarks, strings.ToLower(strings.TrimSpace(s)))
	return strings.NewReplacer("’", "'", "ʼ", "'", "`", "'").Replace(n)
}

// kindLabel reports whether line is only a contract-type label such as "Stage d'été :" (or the model's
// rewrite of it, "Réalisé stage d'été :") rather than a real bullet, and returns the label without the colon.
func kindLabel(line string) (string, bool) {
	t := strings.TrimSpace(line)
	if !strings.HasSuffix(t, ":") {
		return "", false
	}
	label := strings.TrimSpace(strings.TrimSuffix(t, ":"))
	words := strings.Fields(label)
	if len(words) == 0 || len(words) > 5 {
		return "", false
	}
	n := normKind(label)
	for _, k := range kindWords {
		if mentions(n, k) {
			return label, true
		}
	}
	return "", false
}

// dropKindLabels removes contract-type label lines from the bullets; the first one fills kind when it is empty.
func dropKindLabels(desc []string, kind string) ([]string, string) {
	out := make([]string, 0, len(desc))
	for _, d := range desc {
		if label, ok := kindLabel(d); ok {
			if words := strings.Fields(label); kind == "" {
				if len(words) > 1 && strings.HasSuffix(strings.ToLower(words[0]), "é") {
					words = words[1:] // "Réalisé stage d'été" -> "stage d'été"
				}
				if k := strings.Join(words, " "); slices.Contains(kindWords, normKind(k)) {
					kind = truncate(k, 100)
				}
			}
			continue
		}
		out = append(out, d)
	}
	return out, kind
}

// cleanChanges keeps the known detail names once and caps the rewritten count at the number of bullets.
func cleanChanges(ch api.ParseChanges, c api.ResumeContent) api.ParseChanges {
	out := api.ParseChanges{Removed: []string{}}
	bullets := 0
	for _, e := range c.Experience {
		bullets += len(e.Description)
	}
	for _, p := range c.Projects {
		bullets += len(p.Description)
	}
	out.Rewritten = min(max(ch.Rewritten, 0), bullets)
	seen := map[string]bool{}
	for _, r := range ch.Removed {
		r = strings.ToLower(strings.TrimSpace(r))
		for _, ok := range api.RemovableDetails {
			if r == ok && !seen[r] {
				seen[r] = true
				out.Removed = append(out.Removed, r)
			}
		}
	}
	return out
}

// missingSections lists what the CV lacks, for the "what we found" screen (1.2c).
func missingSections(c api.ResumeContent) []string {
	missing := []string{}
	add := func(cond bool, name string) {
		if cond {
			missing = append(missing, name)
		}
	}
	add(c.Contact.Name == "", "name")
	add(c.Contact.Email == "", "email")
	add(c.Contact.Phone == "", "phone")
	add(c.Contact.Location == "", "location")
	add(len(c.Contact.Links) == 0, "links")
	add(c.Summary == "", "summary")
	add(len(c.Experience) == 0, "experience")
	add(len(c.Education) == 0, "education")
	add(len(c.Projects) == 0, "projects")
	add(len(c.Skills) == 0 && len(c.SkillGroups) == 0, "skills")
	add(len(c.Languages) == 0, "languages")
	add(len(c.Certifications) == 0, "certifications")
	return missing
}

// skillAliases maps a normalised spelling to the canonical one used for matching.
var skillAliases = map[string]string{
	"js": "javascript", "ts": "typescript", "golang": "go", "postgres": "postgresql", "postgre": "postgresql",
	"reactjs": "react", "react.js": "react", "node": "nodejs", "node.js": "nodejs", "vuejs": "vue", "vue.js": "vue",
	"k8s": "kubernetes", "ml": "machine learning", "ia": "intelligence artificielle", "c sharp": "c#", "cpp": "c++",
}

var stripMarks = transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)

// normSkill lowercases, removes accents and applies aliases.
func normSkill(s string) string {
	s, _, _ = transform.String(stripMarks, strings.ToLower(strings.TrimSpace(s)))
	s = strings.Join(strings.Fields(s), " ")
	if a, ok := skillAliases[s]; ok {
		return a
	}
	return s
}

// resumeText is every free-text part of the CV, normalised, for finding skills mentioned outside the skills list.
func resumeText(c api.ResumeContent) string {
	parts := []string{c.Summary}
	for _, e := range c.Experience {
		parts = append(parts, e.Title)
		parts = append(parts, e.Description...)
	}
	for _, p := range c.Projects {
		parts = append(parts, p.Name, p.Tech)
		parts = append(parts, p.Description...)
	}
	for _, g := range c.SkillGroups {
		parts = append(parts, g.Items...)
	}
	for _, ce := range c.Certifications {
		parts = append(parts, ce.Name)
	}
	t, _, _ := transform.String(stripMarks, strings.ToLower(strings.Join(parts, " \n ")))
	return t
}

// mentions reports whether skill appears in text as a whole word ("go" must not match "google").
func mentions(text, skill string) bool {
	re, err := regexp.Compile(`(^|[^\pL\pN+#.])` + regexp.QuoteMeta(skill) + `($|[^\pL\pN+#])`)
	return err == nil && re.MatchString(text)
}

// scoreSkills counts the offer's skills present in the CV (skills list or text, case and accent insensitive).
func scoreSkills(c api.ResumeContent, job api.ATSJob) *api.ATSScoreResponse {
	have := map[string]bool{}
	for _, s := range c.Skills {
		have[normSkill(s)] = true
	}
	text := resumeText(c)
	res := &api.ATSScoreResponse{Matched: []string{}, Missing: []string{}}
	seen := map[string]bool{}
	for _, raw := range job.Skills {
		raw = strings.TrimSpace(raw)
		key := normSkill(raw)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		if have[key] || mentions(text, key) {
			res.Matched = append(res.Matched, raw)
		} else {
			res.Missing = append(res.Missing, raw)
		}
	}
	res.Total = len(res.Matched) + len(res.Missing)
	if res.Total > 0 {
		res.Score = (len(res.Matched)*100 + res.Total/2) / res.Total
	}
	return res
}

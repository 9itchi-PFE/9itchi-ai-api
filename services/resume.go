package services

import (
	"regexp"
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

// cleanContent fits a model reply into resume-api's limits so it can be stored as is.
func cleanContent(c api.ResumeContent) api.ResumeContent {
	out := api.ResumeContent{
		Contact: api.Contact{
			Name:     truncate(c.Contact.Name, 200),
			Email:    truncate(c.Contact.Email, 200),
			Phone:    truncate(c.Contact.Phone, 50),
			Location: truncate(c.Contact.Location, 200),
			Links:    cleanList(c.Contact.Links, 20, 300),
		},
		Summary:        truncate(c.Summary, 5000),
		Experience:     []api.Experience{},
		Education:      []api.Education{},
		Skills:         cleanList(c.Skills, 100, 100),
		Languages:      cleanList(c.Languages, 30, 100),
		Certifications: []api.Certification{},
	}
	for _, e := range c.Experience {
		e = api.Experience{
			Company: truncate(e.Company, 200), Title: truncate(e.Title, 200),
			Start: truncate(e.Start, 30), End: truncate(e.End, 30),
			Description: cleanList(e.Description, 30, 1000),
		}
		if e.Company != "" || e.Title != "" || len(e.Description) > 0 {
			out.Experience = append(out.Experience, e)
		}
		if len(out.Experience) == 50 {
			break
		}
	}
	for _, e := range c.Education {
		e = api.Education{School: truncate(e.School, 200), Degree: truncate(e.Degree, 200), Start: truncate(e.Start, 30), End: truncate(e.End, 30)}
		if e.School != "" || e.Degree != "" {
			out.Education = append(out.Education, e)
		}
		if len(out.Education) == 30 {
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
	add(len(c.Skills) == 0, "skills")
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

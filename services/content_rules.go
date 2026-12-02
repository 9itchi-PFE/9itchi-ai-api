package services

import (
	"regexp"
	"strings"
	"unicode/utf8"

	"9itchi-ai-api/models/api"
)

// contentRule fixes one thing models get wrong in a parsed CV. source is the CV text the model read ("" for a
// picture: rules that compare with the text then do nothing). Add a rule here; ParseResume does not change.
type contentRule func(c *api.ResumeContent, source string)

// contentRules run in order after cleanContent has fitted the reply to resume-api's limits.
var contentRules = []contentRule{dropKindLabelLines, restoreSkills, restoreDates}

func applyContentRules(c *api.ResumeContent, source string) {
	for _, rule := range contentRules {
		rule(c, source)
	}
}

// dropKindLabelLines removes "Stage d'été :" style labels the model left in the bullets (see dropKindLabels).
func dropKindLabelLines(c *api.ResumeContent, _ string) {
	for i := range c.Experience {
		e := &c.Experience[i]
		e.Description, e.Kind = dropKindLabels(e.Description, e.Kind)
	}
}

var (
	skillSeparators = regexp.MustCompile(`\s*[,;|•·]\s*|\s+(?:et|and|&)\s+`)
	skillLineLabel  = regexp.MustCompile(`^[^:,;|]{1,40}?\s*:\s*`)
	// skillProseWords mark a sentence cut by commas, not a list of skills ("de" is left out: "Base de données").
	skillProseWords = map[string]bool{"avec": true, "pour": true, "dans": true, "sur": true, "les": true, "des": true,
		"une": true, "with": true, "for": true, "the": true, "using": true, "into": true}
)

const (
	minSkillLineItems = 3  // a list, not a phrase
	minSkillAnchors   = 2  // items the model already took as skills: the line is a skill line
	maxSkillLineItems = 60 // longer lines are not split further
	maxSkillItemWords = 5
	maxSkillItemRunes = 40
)

// restoreSkills puts back the skills a model dropped from a long list. A source line counts as a skill list when
// it is at least three short items and at least two of them are already skills; its other items are added in
// the CV's order, to "skills" and to the skill group that holds most of that line. A bullet line ("- ") must
// carry a label ("Outils : ...") so that "Utilisé Docker, GitLab CI, Kubernetes" in an experience stays out.
func restoreSkills(c *api.ResumeContent, source string) {
	if source == "" || (len(c.Skills) == 0 && len(c.SkillGroups) == 0) {
		return
	}
	known := map[string]bool{}
	for _, s := range c.Skills {
		known[normSkill(s)] = true
	}
	for _, g := range c.SkillGroups {
		for _, s := range g.Items {
			known[normSkill(s)] = true
		}
	}
	anchors := make(map[string]bool, len(known))
	for k := range known {
		anchors[k] = true // only what the model found anchors a line, never a restored item
	}
	for _, line := range strings.Split(source, "\n") {
		items := skillLineItems(line)
		hits := 0
		for _, it := range items {
			if anchors[normSkill(it)] {
				hits++
			}
		}
		if hits < minSkillAnchors {
			continue
		}
		group := groupWithMost(c.SkillGroups, items)
		for _, it := range items {
			key := normSkill(it)
			if known[key] {
				continue
			}
			known[key] = true
			if len(c.Skills) < 100 {
				c.Skills = append(c.Skills, it)
			}
			if group >= 0 && len(c.SkillGroups[group].Items) < 50 {
				c.SkillGroups[group].Items = append(c.SkillGroups[group].Items, it)
			}
		}
	}
}

// skillLineItems splits a source line into short list items, or returns nil when the line is not a list.
func skillLineItems(line string) []string {
	t := strings.TrimSpace(line)
	bullet := strings.HasPrefix(t, "- ")
	t = strings.TrimSpace(strings.TrimPrefix(t, "- "))
	if label := skillLineLabel.FindString(t); label != "" {
		t = t[len(label):]
	} else if bullet {
		return nil
	}
	var items []string
	for _, it := range skillSeparators.Split(t, maxSkillLineItems+1) {
		it = strings.TrimSpace(strings.TrimRight(strings.TrimSpace(it), "."))
		if it == "" {
			continue
		}
		words := strings.Fields(it)
		if len(words) > maxSkillItemWords || utf8.RuneCountInString(it) > maxSkillItemRunes {
			return nil
		}
		for _, w := range words {
			if skillProseWords[strings.ToLower(w)] {
				return nil
			}
		}
		items = append(items, it)
	}
	if len(items) < minSkillLineItems || len(items) > maxSkillLineItems {
		return nil
	}
	return items
}

// groupWithMost is the index of the skill group holding most of items, or -1 when none holds any.
func groupWithMost(groups []api.SkillGroup, items []string) int {
	best, bestHits := -1, 0
	for i, g := range groups {
		in := map[string]bool{}
		for _, s := range g.Items {
			in[normSkill(s)] = true
		}
		hits := 0
		for _, it := range items {
			if in[normSkill(it)] {
				hits++
			}
		}
		if hits > bestHits {
			best, bestHits = i, hits
		}
	}
	return best
}

var (
	yearOnly = regexp.MustCompile(`^(?:19|20)\d{2}$`)
	// dateToken is a month and year as CVs write them: 06/2025, 6-2025, juin 2025, sept. 2025, Jun 2025.
	dateToken = regexp.MustCompile(`(?i)\b(?:(?:0?[1-9]|1[0-2])[/.-]((?:19|20)\d{2})|(?:janv(?:ier)?|f[ée]vr?(?:ier)?|mars|avr(?:il)?|mai|juin|juil(?:let)?|ao[uû]t|sept(?:embre)?|oct(?:obre)?|nov(?:embre)?|d[ée]c(?:embre)?|jan(?:uary)?|feb(?:ruary)?|mar(?:ch)?|apr(?:il)?|may|june?|july?|aug(?:ust)?|sep(?:tember)?|october|november|december)\.?\s+((?:19|20)\d{2}))\b`)
)

// dateWindow is how many lines after an entry's company (or school) line its dates may be printed on.
const dateWindow = 3

type monthYear struct{ text, year string }

// restoreDates puts back the month a model dropped from an experience or education date ("2025" where the CV
// prints "06/2025" or "juin 2025"). It looks only near the entry's company or school line, and replaces a date
// only with one of the same year, so a date is never moved from another entry.
func restoreDates(c *api.ResumeContent, source string) {
	if source == "" {
		return
	}
	lines := strings.Split(source, "\n")
	for i := range c.Experience {
		e := &c.Experience[i]
		e.Start, e.End = monthsNear(lines, firstNonEmpty(e.Company, e.Title), e.Start, e.End)
	}
	for i := range c.Education {
		e := &c.Education[i]
		e.Start, e.End = monthsNear(lines, firstNonEmpty(e.School, e.Degree), e.Start, e.End)
	}
}

// monthsNear returns start and end with their months when start is a bare year and the lines after the anchor
// print that year (and end's) with a month; otherwise it returns them unchanged.
func monthsNear(lines []string, anchor, start, end string) (string, string) {
	anchor = normKind(anchor)
	if !yearOnly.MatchString(start) || utf8.RuneCountInString(anchor) < 3 {
		return start, end
	}
	endYear := yearOnly.MatchString(end)
	for i, line := range lines {
		if !strings.Contains(normKind(line), anchor) {
			continue
		}
		var dates []monthYear
		for _, l := range lines[i:min(i+dateWindow+1, len(lines))] {
			for _, m := range dateToken.FindAllStringSubmatch(l, -1) {
				dates = append(dates, monthYear{text: m[0], year: m[1] + m[2]})
			}
		}
		for k, d := range dates {
			if d.year != start {
				continue
			}
			if !endYear {
				return d.text, end
			}
			if k+1 < len(dates) && dates[k+1].year == end {
				return d.text, dates[k+1].text
			}
		}
	}
	return start, end
}

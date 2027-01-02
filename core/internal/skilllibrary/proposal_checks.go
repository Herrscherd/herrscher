package skilllibrary

import (
	"io/fs"
	"slices"

	"github.com/Herrscherd/herrscher/core/skills"
)

// The checks a proposal can pass, named as the detail of a proposal reports them.
const (
	CheckFrontmatter = "frontmatter"
	CheckSecrets     = "secrets"
	CheckLinks       = "links"
)

func passedChecks(name string, proposed, current fs.FS) []string {
	found := skills.Check(proposed, name)
	passed := []string{}
	if !slices.ContainsFunc(found.Findings(), breaksFrontmatter) {
		passed = append(passed, CheckFrontmatter)
	}
	if !found.Complete() {
		return passed
	}
	if !slices.ContainsFunc(found.Findings(), revealsSecret) {
		passed = append(passed, CheckSecrets)
	}
	if linksKnown(skills.Check(current, name), found) {
		passed = append(passed, CheckLinks)
	}
	return passed
}

func linksKnown(currentReport, proposedReport skills.Report) bool {
	if !currentReport.Complete() {
		return false
	}
	known := make(map[string]bool)
	for _, finding := range currentReport.Findings() {
		if finding.Kind == skills.Link {
			known[finding.Host] = true
		}
	}
	return !slices.ContainsFunc(proposedReport.Findings(), func(finding skills.Finding) bool {
		return finding.Kind == skills.Link && !known[finding.Host]
	})
}

func breaksFrontmatter(finding skills.Finding) bool {
	return slices.Contains([]skills.Kind{
		skills.FrontmatterAbsent, skills.FrontmatterUnclosed,
		skills.NameMissing, skills.NameInvalid, skills.NameMismatch,
		skills.DescriptionMissing, skills.DescriptionEmpty,
	}, finding.Kind)
}

func revealsSecret(finding skills.Finding) bool {
	return finding.Kind == skills.Secret || finding.Kind == skills.PossibleSecret
}

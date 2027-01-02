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

var (
	frontmatterKinds = []skills.Kind{skills.FrontmatterAbsent, skills.FrontmatterUnclosed, skills.NameMissing, skills.NameInvalid, skills.NameMismatch, skills.DescriptionMissing, skills.DescriptionEmpty}
	secretKinds      = []skills.Kind{skills.Secret, skills.PossibleSecret}
)

func passedChecks(name string, proposed, current fs.FS) []string {
	found := skills.Check(proposed, name)
	passed := []string{}
	if !holdsKind(found.Findings(), frontmatterKinds) {
		passed = append(passed, CheckFrontmatter)
	}
	if !found.Complete() {
		return passed
	}
	if !holdsKind(found.Findings(), secretKinds) {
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

func holdsKind(findings []skills.Finding, kinds []skills.Kind) bool {
	return slices.ContainsFunc(findings, func(finding skills.Finding) bool {
		return slices.Contains(kinds, finding.Kind)
	})
}

package sessionforge

import (
	"strconv"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/worktreerules"
)

const (
	issueBranchBug     = "bug"
	issueBranchFix     = "fix"
	issueBranchFeature = "feat"
	issueBranchSlugMax = 48
)

// IssueBranch proposes the branch of an issue: fix for a bug and feat otherwise, then the number and the slug of the title, in the shape of template.
func IssueBranch(issue contracts.Issue, template worktreerules.Template) string {
	kind := issueBranchFeature
	for _, label := range issue.Labels {
		if strings.EqualFold(label, issueBranchBug) {
			kind = issueBranchFix
		}
	}
	return template.Render(worktreerules.Values{
		Type:  kind,
		Issue: strconv.Itoa(issue.Ref.Number()),
		Title: titleSlug(issue.Title),
	})
}

func titleSlug(title string) string {
	var slug strings.Builder
	dash := true
	for _, char := range norm.NFD.String(strings.ToLower(title)) {
		switch {
		case unicode.Is(unicode.Mn, char):
		case char >= 'a' && char <= 'z', char >= '0' && char <= '9':
			slug.WriteRune(char)
			dash = false
		case !dash:
			slug.WriteByte('-')
			dash = true
		}
	}
	return strings.TrimRight(truncateAtDash(strings.Trim(slug.String(), "-")), "-")
}

func truncateAtDash(slug string) string {
	if len(slug) <= issueBranchSlugMax {
		return slug
	}
	cut := strings.LastIndexByte(slug[:issueBranchSlugMax+1], '-')
	if cut <= 0 {
		return slug[:issueBranchSlugMax]
	}
	return slug[:cut]
}

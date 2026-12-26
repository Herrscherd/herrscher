package approvalview

import "github.com/Herrscherd/herrscher/core/internal/approval"

func AlwaysRuleOf(request approval.Request) string {
	if Hides(request) {
		return ""
	}
	rule, exact := approval.RuleFor(request.Tool, request.Subject)
	if !exact {
		return ""
	}
	return rule.String()
}

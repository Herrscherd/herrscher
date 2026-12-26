package approvalview

import (
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/approval"
)

func TestAlwaysRuleIsTheRuleAllowAlwaysWrites(t *testing.T) {
	request := approval.Request{Tool: "Bash", Subject: "go test ./core/host/"}
	rule, exact := approval.RuleFor(request.Tool, request.Subject)
	if !exact {
		t.Fatal("the fixture subject should have an exact rule")
	}
	if got := AlwaysRuleOf(request); got != rule.String() {
		t.Fatalf("always rule = %q, want %q", got, rule.String())
	}
}

func TestAlwaysRuleIsEmptyWhereAllowAlwaysWritesNothing(t *testing.T) {
	inexact := approval.Request{Tool: "Bash", Subject: "rm *"}
	if got := AlwaysRuleOf(inexact); got != "" {
		t.Fatalf("always rule = %q for a subject no exact rule covers, want none", got)
	}
	hidden := approval.Request{Tool: approval.VerbTool, Subject: "schedule add secret", Shown: "schedule add"}
	if got := AlwaysRuleOf(hidden); got != "" {
		t.Fatalf("always rule = %q for a hidden subject, want none", got)
	}
}

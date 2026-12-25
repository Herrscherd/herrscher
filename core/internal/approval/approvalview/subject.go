// Package approvalview is what people see of a request that waits for them: its subject without its secrets, the
// choices it offers, the events that follow it, and the words that tell how it ended.
package approvalview

import (
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/approval"
)

// Subject returns the subject of a request with its secrets masked.
func Subject(request approval.Request) string {
	if request.Tool != approval.VerbTool {
		return cli.RedactCommand(request.Subject)
	}
	if request.Shown == "" {
		return cli.RedactedValue
	}
	return request.Shown
}

// Hides reports whether the subject of a request holds something that is not shown.
func Hides(request approval.Request) bool {
	return request.Subject != "" && Subject(request) != request.Subject
}

// Describe names a request with its subject as it was asked, secrets included: only the people who answer it and the session that asked may read it.
func Describe(request approval.Request) string {
	return call(request.Tool, request.Subject)
}

// Masked names a request with its secrets masked.
func Masked(request approval.Request) string {
	return call(request.Tool, Subject(request))
}

func call(tool, subject string) string {
	if subject == "" {
		return tool
	}
	return tool + "(" + clitext.Excerpt(subject) + ")"
}

func streamed(request approval.Request) string {
	subject := Subject(request)
	if subject == "" {
		return clitext.Excerpt(request.Tool)
	}
	return clitext.Excerpt(request.Tool + "(" + subject + ")")
}

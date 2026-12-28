package usagefeed

import (
	"github.com/Herrscherd/herrscher/core/accounts"
	"github.com/Herrscherd/herrscher/core/internal/state"
	"github.com/Herrscherd/herrscher/core/internal/state/accountview"
	"github.com/Herrscherd/herrscher/core/usage"
)

func projectCountsByAccount(sessions []state.Session, profiles []accounts.Profile) map[usage.AccountKey][]string {
	defaults := make(map[string]string)
	for _, profile := range profiles {
		if profile.Default {
			defaults[profile.Vendor] = profile.Name
		}
	}
	return usage.CountProjects(projectAttachments(sessions), defaults)
}

func projectAttachments(sessions []state.Session) []usage.Attachment {
	attachments := make([]usage.Attachment, 0, len(sessions))
	for index := range sessions {
		sess := &sessions[index]
		if !accountview.UsesLocalAccounts(sess) {
			continue
		}
		attachments = append(attachments, usage.Attachment{
			Vendor:    sess.Vendor,
			Account:   sess.Account,
			ProjectID: sess.MemoryProjectID,
			Project:   sess.MemoryProject,
			Archived:  sess.Archived,
		})
	}
	return attachments
}

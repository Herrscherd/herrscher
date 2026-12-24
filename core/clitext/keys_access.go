package clitext

// Keys of the access prompt and of the refusals an identity reads.
const (
	AccessPrompt                  = "cli.access.prompt"
	AccessRefusalGeneric          = "cli.access.refusal.generic"
	AccessRefusalIdentityUnlinked = "cli.access.refusal.identity_unlinked"
	AccessRefusalNameTaken        = "cli.access.refusal.name_taken"
	AccessRefusalNeedsRole        = "cli.access.refusal.needs_role"
	AccessRefusalOtherPerson      = "cli.access.refusal.other_person"
)

func accessKeys() map[Key][]string {
	return map[Key][]string{
		AccessPrompt:                  {ParamConnection, ParamPerson},
		AccessRefusalGeneric:          nil,
		AccessRefusalIdentityUnlinked: nil,
		AccessRefusalNameTaken:        nil,
		AccessRefusalNeedsRole:        nil,
		AccessRefusalOtherPerson:      nil,
	}
}

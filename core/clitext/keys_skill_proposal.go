package clitext

// Help and text keys of the skill proposals.
const (
	CmdParamSkillReason             = "cli.help.param.skill.reason"
	HostSkillLibProposed            = "cli.host.skill_lib.proposed"
	HostSkillLibAccepted            = "cli.host.skill_lib.accepted"
	HostSkillLibRefused             = "cli.host.skill_lib.refused"
	HostSkillLibProposalRow         = "cli.host.skill_lib.proposal_row"
	HostSkillLibNoProposals         = "cli.host.skill_lib.no_proposals"
	HostSkillLibProposalHeader      = "cli.host.skill_lib.proposal_header"
	HostSkillLibProposalNote        = "cli.host.skill_lib.proposal_note"
	HostSkillLibProposalFile        = "cli.host.skill_lib.proposal_file"
	HostSkillLibProposalTruncated   = "cli.host.skill_lib.proposal_truncated"
	HostSkillLibProposalUnreadable  = "cli.host.skill_lib.proposal_unreadable"
	HostFaultSkillProposalUnknown   = "cli.host.fault.skill_proposal_unknown"
	HostFaultSkillProposalClosed    = "cli.host.fault.skill_proposal_closed"
	HostFaultSkillProposalLimit     = "cli.host.fault.skill_proposal_limit"
	HostFaultSkillProposalNumber    = "cli.host.fault.skill_proposal_number"
	HostFaultSkillProposalMissingID = "cli.host.fault.skill_proposal_id_missing"
)

func skillProposalKeys() map[Key][]string {
	return map[Key][]string{
		CmdParamSkillReason:             nil,
		HostSkillLibProposed:            {ParamName, ParamID},
		HostSkillLibAccepted:            {ParamName, ParamID, ParamVersion},
		HostSkillLibRefused:             {ParamName, ParamID},
		HostSkillLibProposalRow:         {ParamName, ParamID, ParamVersion, ParamAuthor, ParamWhen, ParamNote},
		HostSkillLibNoProposals:         nil,
		HostSkillLibProposalHeader:      {ParamName, ParamID, ParamAuthor, ParamWhen, ParamVersion, ParamCurrent, ParamStatus},
		HostSkillLibProposalNote:        {ParamNote},
		HostSkillLibProposalFile:        {ParamFile},
		HostSkillLibProposalTruncated:   nil,
		HostSkillLibProposalUnreadable:  {ParamName},
		HostFaultSkillProposalUnknown:   {ParamName, ParamID},
		HostFaultSkillProposalClosed:    {ParamName, ParamID},
		HostFaultSkillProposalLimit:     nil,
		HostFaultSkillProposalNumber:    {ParamName},
		HostFaultSkillProposalMissingID: nil,
	}
}

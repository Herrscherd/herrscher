package clitext

// Help and text keys of the skill proposals.
const (
	CmdParamSkillReason             = "cli.help.param.skill.reason"
	CmdParamSkillFile               = "cli.help.param.skill.file"
	HostSkillLibProposed            = "cli.host.skill_lib.proposed"
	HostSkillLibAccepted            = "cli.host.skill_lib.accepted"
	HostSkillLibRefused             = "cli.host.skill_lib.refused"
	HostSkillLibProposalRow         = "cli.host.skill_lib.proposal_row"
	HostSkillLibNoProposals         = "cli.host.skill_lib.no_proposals"
	HostSkillLibProposalHeader      = "cli.host.skill_lib.proposal_header"
	HostSkillLibProposalNote        = "cli.host.skill_lib.proposal_note"
	HostSkillLibProposalFromRepo    = "cli.host.skill_lib.proposal_from_repo"
	HostSkillLibProposalFile        = "cli.host.skill_lib.proposal_file"
	HostSkillLibProposalTruncated   = "cli.host.skill_lib.proposal_truncated"
	HostSkillLibProposalUnreadable  = "cli.host.skill_lib.proposal_unreadable"
	HostSkillLibFileAdded           = "cli.host.skill_lib.file_added"
	HostSkillLibFileRemoved         = "cli.host.skill_lib.file_removed"
	HostSkillLibFileModified        = "cli.host.skill_lib.file_modified"
	HostSkillLibFileBinary          = "cli.host.skill_lib.file_binary"
	HostSkillLibFileBinaryOnly      = "cli.host.skill_lib.file_binary_only"
	HostSkillLibFileExecOn          = "cli.host.skill_lib.file_exec_on"
	HostSkillLibFileExecOff         = "cli.host.skill_lib.file_exec_off"
	HostSkillLibProposalCut         = "cli.host.skill_lib.proposal_cut"
	HostSkillLibProposalDecision    = "cli.host.skill_lib.proposal_decision"
	HostSkillLibProposalReason      = "cli.host.skill_lib.proposal_reason"
	HostFaultSkillProposalFile      = "cli.host.fault.skill_proposal_file"
	HostSkillLibSkillUnreadable     = "cli.host.skill_lib.skill_unreadable"
	HostFaultSkillProposalUnknown   = "cli.host.fault.skill_proposal_unknown"
	HostFaultSkillProposalClosed    = "cli.host.fault.skill_proposal_closed"
	HostFaultSkillProposalLimit     = "cli.host.fault.skill_proposal_limit"
	HostFaultSkillProposalNumber    = "cli.host.fault.skill_proposal_number"
	HostFaultSkillProposalMissingID = "cli.host.fault.skill_proposal_id_missing"
	HostFaultSkillAcceptedOpen      = "cli.host.fault.skill_accepted_open"
	HostFaultSkillNoteTooLong       = "cli.host.fault.skill_note_too_long"
	HostFaultSkillStorage           = "cli.host.fault.skill_storage"
)

func skillProposalKeys() map[Key][]string {
	return map[Key][]string{
		CmdParamSkillReason:             nil,
		CmdParamSkillFile:               nil,
		HostSkillLibProposed:            {ParamName, ParamID},
		HostSkillLibAccepted:            {ParamName, ParamID, ParamVersion},
		HostSkillLibRefused:             {ParamName, ParamID},
		HostSkillLibProposalRow:         {ParamName, ParamID, ParamVersion, ParamAuthor, ParamWhen, ParamNote},
		HostSkillLibNoProposals:         nil,
		HostSkillLibProposalHeader:      {ParamName, ParamID, ParamAuthor, ParamWhen, ParamVersion, ParamCurrent, ParamStatus},
		HostSkillLibProposalNote:        {ParamNote},
		HostSkillLibProposalFromRepo:    {ParamCommit},
		HostSkillLibProposalFile:        {ParamFile},
		HostSkillLibProposalTruncated:   nil,
		HostSkillLibProposalUnreadable:  {ParamName, ParamID},
		HostSkillLibFileAdded:           {ParamFile},
		HostSkillLibFileRemoved:         {ParamFile},
		HostSkillLibFileModified:        {ParamFile},
		HostSkillLibFileBinary:          {ParamFile, ParamBefore, ParamAfter},
		HostSkillLibFileBinaryOnly:      {ParamFile, ParamBytes},
		HostSkillLibFileExecOn:          {ParamFile},
		HostSkillLibFileExecOff:         {ParamFile},
		HostSkillLibProposalCut:         nil,
		HostSkillLibProposalDecision:    {ParamStatus, ParamAuthor},
		HostSkillLibProposalReason:      {ParamReason},
		HostFaultSkillProposalFile:      {ParamName, ParamID, ParamFile},
		HostSkillLibSkillUnreadable:     {ParamName},
		HostFaultSkillProposalUnknown:   {ParamName, ParamID},
		HostFaultSkillProposalClosed:    {ParamName, ParamID},
		HostFaultSkillProposalLimit:     nil,
		HostFaultSkillProposalNumber:    {ParamName},
		HostFaultSkillProposalMissingID: nil,
		HostFaultSkillStorage:           nil,
		HostFaultSkillAcceptedOpen:      {ParamName, ParamID, ParamVersion},
		HostFaultSkillNoteTooLong:       {ParamLimit},
	}
}

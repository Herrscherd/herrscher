package clitext

// Help, flag and reply keys of the skill activation commands.
const (
	CmdParamSkillName    = "cli.help.param.skill.name"
	CmdParamSkillAgent   = "cli.help.param.skill.agent"
	CmdParamSkillDefault = "cli.help.param.skill.default"
	CmdParamSkillWhen    = "cli.help.param.skill.when"
	CmdParamSkillOff     = "cli.help.param.skill.off"
	SkillOnAgent         = "cli.skill.on.agent"
	SkillOnAgentWhen     = "cli.skill.on.agent_when"
	SkillOffAgent        = "cli.skill.off.agent"
	SkillOffAgentEmpty   = "cli.skill.off.agent_empty"
	SkillOnDefault       = "cli.skill.on.default"
	SkillOnDefaultWhen   = "cli.skill.on.default_when"
	SkillOffDefault      = "cli.skill.off.default"
	SkillErrNoName       = "cli.skill.error.no_name"
	SkillErrScope        = "cli.skill.error.scope"
	SkillErrWhenOff      = "cli.skill.error.when_off"
	SkillErrCondition    = "cli.skill.error.condition"
	SkillErrUnknown      = "cli.skill.error.unknown"
	SkillErrLibrary      = "cli.skill.error.library"
	SkillErrName         = "cli.skill.error.name"
)

func skillUseKeys() map[Key][]string {
	return map[Key][]string{
		CommandHelpKey([]string{"skill", "activate"}): nil,
		CmdParamSkillName:    nil,
		CmdParamSkillAgent:   nil,
		CmdParamSkillDefault: nil,
		CmdParamSkillWhen:    nil,
		CmdParamSkillOff:     nil,
		SkillOnAgent:         {ParamName, ParamAgent},
		SkillOnAgentWhen:     {ParamName, ParamAgent, ParamWhen},
		SkillOffAgent:        {ParamName, ParamAgent},
		SkillOffAgentEmpty:   {ParamName, ParamAgent},
		SkillOnDefault:       {ParamName},
		SkillOnDefaultWhen:   {ParamName, ParamWhen},
		SkillOffDefault:      {ParamName},
		SkillErrNoName:       nil,
		SkillErrScope:        nil,
		SkillErrWhenOff:      nil,
		SkillErrCondition:    {ParamWhen},
		SkillErrUnknown:      {ParamName},
		SkillErrLibrary:      {ParamName},
		SkillErrName:         {ParamName},
	}
}

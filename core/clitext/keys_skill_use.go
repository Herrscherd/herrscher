package clitext

// Keys of the skill activation command: its parameters and the replies of skill activate.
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
	SkillErrScope        = "cli.skill.error.scope"
	SkillErrWhenOff      = "cli.skill.error.when_off"
	SkillErrCondition    = "cli.skill.error.condition"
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
		SkillErrScope:        nil,
		SkillErrWhenOff:      nil,
		SkillErrCondition:    {ParamWhen},
	}
}

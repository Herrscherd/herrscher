package bridge

import (
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/contextwindow"
	"github.com/Herrscherd/herrscher/core/skills"
)

const blockSeparator = "\n\n"

type injectedBlock struct {
	part    contracts.ContextPart
	text    string
	omitted bool
}

type turnContext struct {
	blocks         []injectedBlock
	selfToolsBytes int
}

func composeTurnContext(memCtx string, eng *skills.Engine, aff affordances, message string, lang i18n.Language) turnContext {
	memoryBlock := injectedBlock{part: contracts.ContextMemory, text: memCtx}
	skillBlock := injectedBlock{part: contracts.ContextSkills, text: skillsBlock(eng, message, lang, aff.skillMessages)}
	stable := []injectedBlock{
		{part: contracts.ContextDelegation, text: delegationBlock(aff.log, aff.roster, lang)},
		{part: contracts.ContextCapabilities, text: capabilitiesBlock(aff.caps)},
		{part: contracts.ContextIdentity, text: identityBlock(aff.user)},
	}
	if aff.stable {
		return turnContext{blocks: append(stable, skillBlock, memoryBlock), selfToolsBytes: aff.selfTools}
	}
	return turnContext{blocks: append([]injectedBlock{memoryBlock, skillBlock}, stable...), selfToolsBytes: aff.selfTools}
}

func (c turnContext) String() string {
	texts := make([]string, 0, len(c.blocks))
	for _, block := range c.blocks {
		if block.text != "" && !block.omitted {
			texts = append(texts, block.text)
		}
	}
	return strings.Join(texts, blockSeparator)
}

func (c turnContext) sizes() []contracts.InjectedPart {
	parts := make([]contracts.InjectedPart, 0, len(c.blocks))
	for _, block := range c.blocks {
		parts = append(parts, contracts.InjectedPart{Part: block.part, Tokens: contextwindow.EstimateTokens(block.text)})
	}
	if c.selfToolsBytes > 0 {
		parts = append(parts, contracts.InjectedPart{Part: contracts.ContextSelfTools, Tokens: contextwindow.EstimateBytes(c.selfToolsBytes)})
	}
	return parts
}

func skillsBlock(eng *skills.Engine, message string, lang i18n.Language, messages *bridgeMessages) string {
	if eng == nil {
		return ""
	}
	notes := newSkillNotices(lang, messages)
	parts := make([]string, 0, skillPartsCap)
	if menu := eng.Menu(message, notes); menu != "" {
		parts = append(parts, menu)
	}
	if exp := eng.Expansions(notes); exp != "" {
		parts = append(parts, exp)
	}
	return strings.Join(parts, blockSeparator)
}

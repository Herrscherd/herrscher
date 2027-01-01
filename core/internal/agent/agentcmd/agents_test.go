package agentcmd_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

func TestAgentCreateFilesTheAgentUnderItsSlug(t *testing.T) {
	opened := newDesk(t)
	opened.must(t, "agent", "create", "--name", "Roblox Dev", "--soul", "PERSONA", "--backend", "cedar", "--cmd", "cedar --model gum-5.6")
	created, found := opened.store.Get("roblox-dev")
	if !found || created.Backend != "cedar" || created.Cmd != "cedar --model gum-5.6" {
		t.Fatalf("roblox-dev = %+v (found %v), want the cedar agent with its command", created, found)
	}
	if text := opened.must(t, "agent", "list"); !strings.Contains(text, "roblox-dev") {
		t.Fatalf("the list lacks the created agent: %q", text)
	}
}

func TestAgentCreateRefusesTheRemovedMCPParameter(t *testing.T) {
	opened := newDesk(t)
	requireKey(t, opened.refused(t, "agent", "create", "--name", "roblox", "--mcp", "neublox serve"), clitext.HostErrAgentMCPRemoved)
	if opened.has("roblox") {
		t.Fatal("a refused creation left an agent behind")
	}
}

func TestAgentCreateRefusesANameWithNoUsableLetter(t *testing.T) {
	opened := newDesk(t)
	opened.lang = i18n.French
	err := opened.refused(t, "agent", "create", "--name", "🙂")
	want := clitext.NewMessages().For(i18n.French).Text(clitext.HostAgentHintName, nil)
	if invalid, found := errors.AsType[*cli.InvalidValueError](err); !found || invalid.Hint != want {
		t.Fatalf("err = %v, want an invalid value with the hint %q", err, want)
	}
}

func TestAgentCreateNeedsAName(t *testing.T) {
	requireMention(t, newDesk(t).refused(t, "agent", "create"), "--name")
}

func TestAgentCreateRefusesANameAlreadyTaken(t *testing.T) {
	requireCode(t, deskWithRin(t).refused(t, "agent", "create", "--name", rin), contracts.CodeAgentExists)
}

func TestAgentRenameMovesTheAgentWhenItHasNoBot(t *testing.T) {
	opened := deskWithRin(t)
	opened.must(t, "agent", "rename", "--name", rin, "--new-name", "ren")
	if opened.has(rin) {
		t.Fatal("rin still exists after the rename")
	}
	if got := opened.shown(t, "ren").Name; got != "ren" {
		t.Fatalf("renamed agent = %q, want ren", got)
	}
}

func TestAgentRenameNeedsANewName(t *testing.T) {
	opened := deskWithRin(t)
	requireMention(t, opened.refused(t, "agent", "rename", "--name", rin), "--new-name")
	if !opened.has(rin) {
		t.Fatal("rin disappeared after a refused rename")
	}
}

func TestAnAgentWithABotIsRenamedWithItsTokenButNotDeleted(t *testing.T) {
	for _, gatewayKind := range []string{runningGateway, stoppedGateway} {
		t.Run(gatewayKind, func(t *testing.T) {
			opened := deskWithRin(t, gatewayKind)
			opened.must(t, "agent", "rename", "--name", rin, "--new-name", "ren")
			if got := opened.tokens.values[agent.BotTokenKey(gatewayKind, "ren")]; got != "token" {
				t.Fatalf("the token under the new name = %q, want the moved token", got)
			}
			if _, left := opened.tokens.values[agent.BotTokenKey(gatewayKind, rin)]; left {
				t.Fatal("the old key must leave the vault")
			}
			requireKey(t, opened.refused(t, "agent", "delete", "--name", "ren"), clitext.HostErrAgentHasBot)
			if !opened.has("ren") {
				t.Fatal("ren disappeared after a refusal")
			}
		})
	}
}

func TestAgentDeleteRemovesTheAgent(t *testing.T) {
	opened := deskWithRin(t)
	opened.must(t, "agent", "delete", "--name", rin)
	if opened.has(rin) {
		t.Fatal("rin still exists after the delete")
	}
}

func TestAgentDeleteNamesTheSessionsThatKeepItsName(t *testing.T) {
	opened := deskWithRin(t)
	opened.sessions[rin] = []string{"work", "draft"}
	if text := opened.must(t, "agent", "delete", "--name", rin); !strings.Contains(text, "draft and work") {
		t.Fatalf("the answer does not name the linked sessions in order: %q", text)
	}
}

func TestAgentSetSoulReplacesThePersona(t *testing.T) {
	opened := deskWithRin(t)
	opened.must(t, "agent", "set-soul", "--name", rin, "--soul", "You review diffs.")
	if got := opened.shown(t, rin).Soul; got != "You review diffs." {
		t.Fatalf("soul = %q, want the new persona", got)
	}
}

func TestAgentSetDefaultMarksTheAgentAndClears(t *testing.T) {
	opened := deskWithRin(t)
	opened.must(t, "agent", "set-default", "--name", rin)
	if !opened.shown(t, rin).Default {
		t.Fatal("rin is not the default agent after set-default")
	}
	opened.must(t, "agent", "set-default")
	if opened.shown(t, rin).Default {
		t.Fatal("rin is still the default agent after clearing")
	}
}

func TestAgentSetDefaultRefusesAnUnknownAgent(t *testing.T) {
	requireCode(t, newDesk(t).refused(t, "agent", "set-default", "--name", "ghost"), contracts.CodeAgentNotFound)
}

func TestAgentSetDefaultReviewerHoldsOneReviewerAtATime(t *testing.T) {
	opened := deskWithRin(t)
	opened.must(t, "agent", "create", "--name", "vera", "--soul", "persona")
	opened.must(t, "agent", "set-default-reviewer", "--name", rin)
	opened.must(t, "agent", "set-default-reviewer", "--name", "vera")
	if got := reviewersOf(opened.listed(t)); strings.Join(got, " ") != "vera" {
		t.Fatalf("default reviewers = %v, want only vera", got)
	}
	if opened.shown(t, rin).Default {
		t.Fatal("setting the default reviewer changed the default agent")
	}
	opened.must(t, "agent", "set-default-reviewer")
	if got := reviewersOf(opened.listed(t)); len(got) != 0 {
		t.Fatalf("default reviewers = %v after clearing, want none", got)
	}
}

func TestDefaultReviewerFollowsTheAgentThroughRenameAndDelete(t *testing.T) {
	opened := deskWithRin(t)
	opened.must(t, "agent", "set-default-reviewer", "--name", rin)
	opened.must(t, "agent", "rename", "--name", rin, "--new-name", "ren")
	if got := reviewersOf(opened.listed(t)); strings.Join(got, " ") != "ren" {
		t.Fatalf("default reviewers after the rename = %v, want ren", got)
	}
	opened.must(t, "agent", "delete", "--name", "ren")
	if got := reviewersOf(opened.listed(t)); len(got) != 0 {
		t.Fatalf("default reviewers after the delete = %v, want none", got)
	}
	opened.must(t, "agent", "create", "--name", "ren", "--soul", "persona")
	if got := reviewersOf(opened.listed(t)); len(got) != 0 {
		t.Fatalf("an agent created under the deleted reviewer's name = default reviewers %v, want none", got)
	}
}

func TestAgentSetDefaultReviewerRefusesAnUnknownAgent(t *testing.T) {
	requireCode(t, newDesk(t).refused(t, "agent", "set-default-reviewer", "--name", "ghost"), contracts.CodeAgentNotFound)
}

func reviewersOf(agents []shownProfile) []string {
	var names []string
	for index := range agents {
		if agents[index].DefaultReviewer {
			names = append(names, agents[index].Name)
		}
	}
	return names
}

func TestSetReplyTakesTheRuleAndChannelsAsOperands(t *testing.T) {
	opened := deskWithRin(t)
	opened.must(t, "agent", "set-reply", rin, "channels", "chat:111", "other:-9")
	got := opened.shown(t, rin)
	if got.Reply != gateway.ReplyInChannels.String() || strings.Join(got.Channels, " ") != "chat:111 other:-9" {
		t.Fatalf("reply = %q in %v, want channels in both conversations", got.Reply, got.Channels)
	}
}

func TestSetReplyRefusesAnUnknownRuleWithoutEchoingIt(t *testing.T) {
	opened := deskWithRin(t)
	err := opened.refused(t, "agent", "set-reply", rin, "shouting")
	if !errors.Is(err, gateway.ErrUnknownReplyRule) {
		t.Fatalf("err = %v, want an unknown reply rule", err)
	}
	if !strings.Contains(err.Error(), gateway.ReplyOnMention.String()) || strings.Contains(err.Error(), "shouting") {
		t.Fatalf("the refusal must list the known rules and not echo the refused one: %q", err)
	}
	opened.requireReply(t, gateway.ReplyOnMention)
}

func TestSetReplyRefusesABadChannelAndKeepsTheRule(t *testing.T) {
	opened := deskWithRin(t)
	if err := opened.refused(t, "agent", "set-reply", rin, "never", "chat"); !errors.Is(err, agent.ErrBadChannel) {
		t.Fatalf("err = %v, want a bad channel", err)
	}
	opened.requireReply(t, gateway.ReplyOnMention)
}

func TestSetReplyTakesEffectAtOnceInTheDirectory(t *testing.T) {
	opened := deskWithRin(t)
	if got := opened.voices.AgentVoices(runningGateway)[0].Reply; got != gateway.ReplyOnMention {
		t.Fatalf("reply before set-reply = %v, want mention", got)
	}
	opened.must(t, "agent", "set-reply", rin, "never")
	if got := opened.voices.AgentVoices(runningGateway)[0].Reply; got != gateway.ReplyNever {
		t.Fatalf("reply after set-reply = %v, want never at once", got)
	}
}

func TestSetReplyKeepsTheChannelsWhenTheRuleCannotBeWritten(t *testing.T) {
	opened := deskWithRin(t)
	opened.must(t, "agent", "set-reply", rin, "mention", "chat:222")
	rulePath := filepath.Join(opened.store.Root(), rin, "reply")
	if err := os.Remove(rulePath); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(rulePath, 0o755); err != nil {
		t.Fatal(err)
	}
	requireKey(t, opened.refused(t, "agent", "set-reply", rin, "channels", "chat:111"), clitext.HostErrSetVoice)
	channels, err := opened.store.Channels(rin)
	if err != nil || len(channels) != 1 || channels[0].String() != "chat:222" {
		t.Fatalf("channels = %v, %v, want the previous chat:222", channels, err)
	}
}

func TestSetReplyOfAnUnknownAgentKeepsItsNotice(t *testing.T) {
	requireCode(t, newDesk(t).refused(t, "agent", "set-reply", "ghost", "never"), contracts.CodeAgentNotFound)
}

func (d *desk) requireReply(t *testing.T, want gateway.ReplyRule) {
	t.Helper()
	if got := d.shown(t, rin).Reply; got != want.String() {
		t.Fatalf("reply = %q, want %q", got, want)
	}
}

func TestRenameGivesTheNewNameToBotsThatInheritIt(t *testing.T) {
	opened := deskWithRin(t)
	platform := platformOf(t, opened)
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--inherit-name", "on")
	platform.writes = nil
	opened.must(t, "agent", "rename", "--name", rin, "--new-name", "ren")
	if len(platform.writes) != 1 || platform.writes[0].Nickname == nil || *platform.writes[0].Nickname != "ren" {
		t.Fatalf("writes = %+v, want the new name written as nickname", platform.writes)
	}
}

func TestRenameLeavesBotsThatDoNotInheritTheNameAlone(t *testing.T) {
	opened := deskWithRin(t)
	platform := platformOf(t, opened)
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--about", "a helper")
	platform.writes = nil
	opened.must(t, "agent", "rename", "--name", rin, "--new-name", "ren")
	if len(platform.writes) != 0 {
		t.Fatalf("writes = %+v, want none for a bot that keeps its nickname", platform.writes)
	}
}

func TestRenameNamesTheGatewayThatDidNotFollowTheName(t *testing.T) {
	opened := deskWithRin(t)
	platform := platformOf(t, opened)
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--inherit-name", "on")
	platform.writeErr = gateway.ErrBotProfileRefused
	text := opened.must(t, "agent", "rename", "--name", rin, "--new-name", "ren")
	if !strings.Contains(text, runningGateway) {
		t.Fatalf("reply = %q, want it to name %s", text, runningGateway)
	}
	if opened.shown(t, "ren").Name != "ren" {
		t.Fatal("the agent was not renamed although the bot refused to follow")
	}
}

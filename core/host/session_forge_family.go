package host

import (
	"context"
	"errors"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/cli"
	"github.com/Herrscherd/herrscher/core/clitext"
)

const sessionResource = contracts.Resource(nsSession)

func (p sessionPRs) commands() ([]contracts.Command, error) {
	var failures []error
	name := func(text string) contracts.Name { return cli.TreeName(text, &failures) }
	commands := []contracts.Command{
		contracts.Group(
			name(verbPR),
			p.openLeaf(name),
			p.statusLeaf(name),
			p.showLeaf(name),
			p.checksLeaf(name),
			p.commentsLeaf(name),
			p.replyLeaf(name),
			p.readyLeaf(name),
			p.resolveLeaf(name),
			p.commentLineLeaf(name),
			p.approveLeaf(name),
			p.requestChangesLeaf(name),
			p.mergeLeaf(name),
			p.inboxLeaf(name),
			p.fileLeaf(name),
			p.commitsLeaf(name),
		),
		contracts.Group(
			name(verbIssue),
			p.issueListLeaf(name),
			p.issueShowLeaf(name),
			p.issueOpenLeaf(name),
			p.issueCommentLeaf(name),
		),
	}
	if len(failures) > 0 {
		return nil, errors.Join(failures...)
	}
	return commands, nil
}

func (p sessionPRs) openLeaf(name func(string) contracts.Name) contracts.LeafNode {
	return contracts.Leaf(name(verbPROpen), contracts.EffectSend, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		return cli.Data(p.openPR(ctx, input))
	}).Bound(sessionPRForgeLimit).Sessions(contracts.SessionAll).Access(sessionResource).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true).
		ValueParam(paramTitle, clitext.CmdParamSessionPRTitle, true).
		ValueParam(paramBody, clitext.CmdParamSessionPRBody, false).
		ValueParam(paramBase, clitext.CmdParamSessionPRBase, false).
		Param(paramDraft, clitext.CmdParamSessionPRDraft, false)
}

func (p sessionPRs) statusLeaf(name func(string) contracts.Name) contracts.LeafNode {
	return contracts.Leaf(name(verbPRStatus), contracts.EffectRead, p.status).Bound(sessionPRForgeLimit).Sessions(contracts.SessionAll).Role(contracts.RoleViewer).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true)
}

func (p sessionPRs) showLeaf(name func(string) contracts.Name) contracts.LeafNode {
	return contracts.Leaf(name(verbPRShow), contracts.EffectRead, p.show).Bound(sessionPRForgeLimit).Role(contracts.RoleViewer).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true)
}

func (p sessionPRs) checksLeaf(name func(string) contracts.Name) contracts.LeafNode {
	return contracts.Leaf(name(verbPRChecks), contracts.EffectRead, p.checks).Bound(sessionPRForgeLimit).Sessions(contracts.SessionAll).Role(contracts.RoleViewer).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true)
}

func (p sessionPRs) commentsLeaf(name func(string) contracts.Name) contracts.LeafNode {
	return contracts.Leaf(name(verbPRComments), contracts.EffectRead, p.comments).Bound(sessionPRForgeLimit).Sessions(contracts.SessionAll).Role(contracts.RoleViewer).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true)
}

func (p sessionPRs) replyLeaf(name func(string) contracts.Name) contracts.LeafNode {
	return contracts.Leaf(name(verbPRReply), contracts.EffectSend, p.reply).Bound(sessionPRForgeLimit).Sessions(contracts.SessionAll).Access(sessionResource).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true).
		ValueParam(paramThread, clitext.CmdParamSessionPRThread, true).
		ValueParam(paramBody, clitext.CmdParamSessionPRReplyBody, true)
}

func (p sessionPRs) readyLeaf(name func(string) contracts.Name) contracts.LeafNode {
	return contracts.Leaf(name(verbPRReady), contracts.EffectSend, p.ready).Bound(sessionPRForgeLimit).Sessions(contracts.SessionAll).Reach(contracts.UIReachAll()).Access(sessionResource).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true)
}

func (p sessionPRs) resolveLeaf(name func(string) contracts.Name) contracts.LeafNode {
	return contracts.Leaf(name(verbPRResolve), contracts.EffectSend, p.resolve).Bound(sessionPRForgeLimit).Sessions(contracts.SessionAll).Reach(contracts.UIReachAll()).Access(sessionResource).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true).
		ValueParam(paramThread, clitext.CmdParamSessionPRThread, true)
}

func (p sessionPRs) commentLineLeaf(name func(string) contracts.Name) contracts.LeafNode {
	return contracts.Leaf(name(verbPRCommentLine), contracts.EffectSend, p.commentLine).Bound(sessionPRForgeLimit).Sessions(contracts.SessionAll).Reach(contracts.UIReachAll()).Access(sessionResource).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true).
		ValueParam(paramPath, clitext.CmdParamSessionPRPath, true).
		ValueParam(paramLine, clitext.CmdParamSessionPRLine, true).
		ValueParam(paramSide, clitext.CmdParamSessionPRSide, false).
		ValueParam(paramBody, clitext.CmdParamSessionPRLineBody, true)
}

func (p sessionPRs) approveLeaf(name func(string) contracts.Name) contracts.LeafNode {
	return contracts.Leaf(name(verbPRApprove), contracts.EffectSend, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		return p.submitVerdict(ctx, input, contracts.ReviewVerdictApprove, clitext.SessionPRApproved)
	}).Bound(sessionPRForgeLimit).Role(contracts.RoleOperator).Stewards(contracts.SessionAsks).Reach(contracts.UIReachAll()).Access(sessionResource).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true).
		ValueParam(paramBody, clitext.CmdParamSessionPRVerdictBody, false)
}

func (p sessionPRs) requestChangesLeaf(name func(string) contracts.Name) contracts.LeafNode {
	return contracts.Leaf(name(verbPRRequestChanges), contracts.EffectSend, func(ctx context.Context, input contracts.Input) (contracts.Result, error) {
		return p.submitVerdict(ctx, input, contracts.ReviewVerdictRequestChanges, clitext.SessionPRChangesRequested)
	}).Bound(sessionPRForgeLimit).Role(contracts.RoleOperator).Stewards(contracts.SessionAsks).Reach(contracts.UIReachAll()).Access(sessionResource).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true).
		ValueParam(paramBody, clitext.CmdParamSessionPRVerdictBody, true)
}

func (p sessionPRs) mergeLeaf(name func(string) contracts.Name) contracts.LeafNode {
	return contracts.Leaf(name(verbPRMerge), contracts.EffectAdmin, p.merge).Bound(sessionPRForgeLimit).Role(contracts.RoleOperator).Stewards(contracts.SessionAsks).Reach(contracts.UIReachAll()).Access(sessionResource).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true).
		ValueParam(paramConfirm, clitext.CmdParamSessionPRConfirm, true)
}

func (p sessionPRs) inboxLeaf(name func(string) contracts.Name) contracts.LeafNode {
	return contracts.Leaf(name(verbPRInbox), contracts.EffectRead, p.inbox).Bound(sessionPRForgeLimit).Sessions(contracts.SessionAll).Role(contracts.RoleViewer)
}

func (p sessionPRs) fileLeaf(name func(string) contracts.Name) contracts.LeafNode {
	return contracts.Leaf(name(verbPRFile), contracts.EffectRead, p.file).Bound(sessionPRForgeLimit).Sessions(contracts.SessionAll).Role(contracts.RoleViewer).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true).
		ValueParam(paramPath, clitext.CmdParamSessionPRPath, true).
		ValueParam(paramLine, clitext.CmdParamSessionPRLine, false)
}

func (p sessionPRs) commitsLeaf(name func(string) contracts.Name) contracts.LeafNode {
	return contracts.Leaf(name(verbPRCommits), contracts.EffectRead, p.commits).Bound(sessionPRForgeLimit).Sessions(contracts.SessionAll).Role(contracts.RoleViewer).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionName, true)
}

func (p sessionPRs) issueListLeaf(name func(string) contracts.Name) contracts.LeafNode {
	return contracts.Leaf(name(verbIssueList), contracts.EffectRead, p.listIssues).Bound(sessionPRForgeLimit).Sessions(contracts.SessionAll).Role(contracts.RoleViewer).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionIssueName, true).
		ValueParam(paramState, clitext.CmdParamSessionIssueState, false).
		ValueParam(paramLabels, clitext.CmdParamSessionIssueLabels, false).
		ValueParam(paramLimit, clitext.CmdParamSessionIssueLimit, false)
}

func (p sessionPRs) issueShowLeaf(name func(string) contracts.Name) contracts.LeafNode {
	return contracts.Leaf(name(verbIssueShow), contracts.EffectRead, p.showIssue).Bound(sessionPRForgeLimit).Sessions(contracts.SessionAll).Role(contracts.RoleViewer).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionIssueName, true).
		ValueParam(paramNumber, clitext.CmdParamSessionIssueNumber, true)
}

func (p sessionPRs) issueOpenLeaf(name func(string) contracts.Name) contracts.LeafNode {
	return contracts.Leaf(name(verbIssueOpen), contracts.EffectSend, p.openIssue).Bound(sessionPRForgeLimit).Sessions(contracts.SessionAll).Access(sessionResource).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionIssueName, true).
		ValueParam(paramTitle, clitext.CmdParamSessionIssueTitle, true).
		ValueParam(paramBody, clitext.CmdParamSessionIssueBody, false).
		ValueParam(paramLabels, clitext.CmdParamSessionIssueLabels, false)
}

func (p sessionPRs) issueCommentLeaf(name func(string) contracts.Name) contracts.LeafNode {
	return contracts.Leaf(name(verbIssueComment), contracts.EffectSend, p.commentIssue).Bound(sessionPRForgeLimit).Sessions(contracts.SessionAll).Access(sessionResource).SessionParam(paramName).
		Param(paramName, clitext.CmdParamSessionIssueName, true).
		ValueParam(paramNumber, clitext.CmdParamSessionIssueNumber, true).
		ValueParam(paramBody, clitext.CmdParamSessionIssueBody, true)
}

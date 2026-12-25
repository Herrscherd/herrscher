package approvalhook

import (
	"encoding/json"
	"fmt"
	"maps"

	"github.com/Herrscherd/herrscher/core/clitext"
)

const (
	allowed = "allow"
	denied  = "deny"
)

type verdict struct {
	Decision string `json:"decision"`
	Reason   string `json:"reason"`

	input map[string]any
}

func (v verdict) known() bool {
	return v.Decision == allowed || v.Decision == denied
}

func (h *Hook) decide(given verdict, called payload) error {
	if given.Decision == allowed {
		given.input = h.rewritten(called)
	}
	return h.write(given)
}

func (h *Hook) rewritten(called payload) map[string]any {
	if h.needs.Rewrite == nil || called.ToolName != shellTool {
		return nil
	}
	command, isText := called.ToolInput[shellCommand].(string)
	if !isText {
		return nil
	}
	replacement, ok := h.needs.Rewrite(command)
	if !ok {
		return nil
	}
	input := maps.Clone(called.ToolInput)
	input[shellCommand] = replacement
	return input
}

type answered struct {
	HookSpecificOutput decision `json:"hookSpecificOutput"`
}

type decision struct {
	HookEventName            string         `json:"hookEventName"`
	PermissionDecision       string         `json:"permissionDecision"`
	PermissionDecisionReason string         `json:"permissionDecisionReason,omitempty"`
	UpdatedInput             map[string]any `json:"updatedInput,omitempty"`
}

func (h *Hook) write(given verdict) error {
	line, err := json.Marshal(answered{HookSpecificOutput: decision{
		HookEventName:            answeredEvent,
		PermissionDecision:       given.Decision,
		PermissionDecisionReason: given.Reason,
		UpdatedInput:             given.input,
	}})
	if err != nil {
		return err
	}
	if _, err = fmt.Fprintf(h.needs.Out, "%s\n", line); err != nil {
		h.note(h.text(clitext.HookDecisionUnwritable, clitext.Params{clitext.ParamDecision: given.Decision}))
		return err
	}
	return nil
}

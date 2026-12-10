package agent

import (
	"encoding/json"
	"slices"
)

const (
	hooksSetting   = "hooks"
	commandSetting = "command"
)

func replaceApprovalHooks(document, template jsonObject) error {
	if !holdsApprovalHook(template) {
		return nil
	}
	return dropApprovalHooks(document)
}

func holdsApprovalHook(settings jsonObject) bool {
	return slices.ContainsFunc(approvalGroups(settings), func(group json.RawMessage) bool {
		return slices.ContainsFunc(handlersOf(group), isApprovalHandler)
	})
}

func dropApprovalHooks(settings jsonObject) error {
	if !holdsApprovalHook(settings) {
		return nil
	}
	var kept []json.RawMessage
	for _, group := range approvalGroups(settings) {
		left, keep, err := withoutApprovalHandlers(group)
		if err != nil {
			return err
		}
		if keep {
			kept = append(kept, left)
		}
	}
	return editParent(settings, []string{hooksSetting, approvalEvent}, func(events jsonObject, event string) error {
		if len(kept) == 0 {
			delete(events, event)
			return nil
		}
		return store(events, event, kept)
	})
}

func withoutApprovalHandlers(group json.RawMessage) (json.RawMessage, bool, error) {
	handlers := handlersOf(group)
	if !slices.ContainsFunc(handlers, isApprovalHandler) {
		return group, true, nil
	}
	handlers = slices.DeleteFunc(handlers, isApprovalHandler)
	if len(handlers) == 0 {
		return nil, false, nil
	}
	section, _ := decodeObject(group)
	if err := store(section, hooksSetting, handlers); err != nil {
		return nil, false, err
	}
	left, err := json.Marshal(section)
	return left, true, err
}

func approvalGroups(settings jsonObject) []json.RawMessage {
	events, _ := decodeObject(settings[hooksSetting])
	groups, _ := decodeList(events[approvalEvent])
	return groups
}

func handlersOf(group json.RawMessage) []json.RawMessage {
	section, _ := decodeObject(group)
	handlers, _ := decodeList(section[hooksSetting])
	return handlers
}

func isApprovalHandler(handler json.RawMessage) bool {
	fields, _ := decodeObject(handler)
	var command string
	if err := json.Unmarshal(fields[commandSetting], &command); err != nil {
		return false
	}
	return isApprovalHookCommand(command)
}

func modelWithoutApprovalHooks(settings []byte) ([]byte, error) {
	model, isObject := decodeObject(settings)
	if !isObject || !holdsApprovalHook(model) {
		return settings, nil
	}
	if err := dropApprovalHooks(model); err != nil {
		return nil, err
	}
	return encodeJSON(model)
}

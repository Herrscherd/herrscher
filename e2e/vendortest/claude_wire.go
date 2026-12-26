package vendortest

import (
	"encoding/json"
	"fmt"
	"io"
	"strconv"
)

type contentBlock struct {
	Type  string          `json:"type"`
	Text  string          `json:"text,omitempty"`
	ID    string          `json:"id,omitempty"`
	Name  string          `json:"name,omitempty"`
	Input json.RawMessage `json:"input,omitempty"`
}

type assistantEvent struct {
	Type       string `json:"type"`
	IsAPIError bool   `json:"isApiErrorMessage,omitempty"`
	Message    struct {
		Model   string         `json:"model,omitempty"`
		Content []contentBlock `json:"content"`
		Usage   *messageUsage  `json:"usage,omitempty"`
	} `json:"message"`
}

type messageUsage struct {
	InputTokens int `json:"input_tokens"`
}

func assistantUsage(tokens int) assistantEvent {
	event := assistantEvent{Type: wordAssistant}
	event.Message.Content = []contentBlock{}
	event.Message.Usage = &messageUsage{InputTokens: tokens}
	return event
}

func assistantText(text string) assistantEvent {
	event := assistantEvent{Type: wordAssistant}
	event.Message.Content = []contentBlock{{Type: contentBlockTypeText, Text: text}}
	return event
}

func apiErrorText(text string) assistantEvent {
	event := assistantText(text)
	event.IsAPIError = true
	event.Message.Model = "<synthetic>"
	return event
}

func toolUseID(call int) string {
	return "toolu_" + strconv.Itoa(call)
}

func assistantTool(call int, tool step) assistantEvent {
	event := assistantEvent{Type: wordAssistant}
	event.Message.Content = []contentBlock{{Type: valueToolUse, ID: toolUseID(call), Name: tool.tool, Input: tool.input}}
	return event
}

type toolResultBlock struct {
	Type      string `json:"type"`
	ToolUseID string `json:"tool_use_id"`
	Content   string `json:"content"`
	IsError   bool   `json:"is_error"`
}

type toolResultEvent struct {
	Type    string `json:"type"`
	Message struct {
		Role    string            `json:"role"`
		Content []toolResultBlock `json:"content"`
	} `json:"message"`
}

func toolResultOf(id string, outcome verdict) toolResultEvent {
	block := toolResultBlock{Type: "tool_result", ToolUseID: id, Content: toolDoneText, IsError: !outcome.allowed}
	if !outcome.allowed {
		block.Content = outcome.reason
	}
	event := toolResultEvent{Type: "user"}
	event.Message.Role = "user"
	event.Message.Content = []toolResultBlock{block}
	return event
}

type tokenUsage struct {
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
}

type resultFields struct {
	Type      string     `json:"type"`
	Subtype   string     `json:"subtype"`
	IsError   bool       `json:"is_error"`
	SessionID string     `json:"session_id"`
	CostUSD   float64    `json:"total_cost_usd"`
	Usage     tokenUsage `json:"usage"`
}

type resultEvent struct {
	resultFields

	Result string `json:"result"`
}

type failedResultEvent struct {
	resultFields

	Errors []string `json:"errors"`
}

type sessionEvent struct {
	Type      string `json:"type"`
	Subtype   string `json:"subtype"`
	SessionID string `json:"session_id"`
}

func sessionInit(id string) sessionEvent {
	return sessionEvent{Type: "system", Subtype: "init", SessionID: id}
}

type authStatus struct {
	LoggedIn bool `json:"loggedIn"`
}

type servedModel struct {
	Value       string `json:"value"`
	DisplayName string `json:"displayName"`
}

type controlEvent struct {
	Type     string `json:"type"`
	Response struct {
		Subtype   string `json:"subtype"`
		RequestID string `json:"request_id"`
		Response  struct {
			Models []servedModel `json:"models"`
		} `json:"response"`
	} `json:"response"`
}

func servedModels(requestID string) controlEvent {
	event := controlEvent{Type: "control_response"}
	event.Response.Subtype = valueSuccess
	event.Response.RequestID = requestID
	event.Response.Response.Models = []servedModel{{Value: Model, DisplayName: Model}}
	return event
}

const charsPerToken = 4

func (r *replay) fields(subtype string, isError bool, prompt, text string, reported int) resultFields {
	usage := tokenUsage{InputTokens: len(prompt)/charsPerToken + 1, OutputTokens: len(text)/charsPerToken + 1}
	if reported > 0 {
		usage.InputTokens = reported
	}
	return resultFields{
		Type:      wordResult,
		Subtype:   subtype,
		IsError:   isError,
		SessionID: r.sessionID,
		Usage:     usage,
	}
}

func (r *replay) result(text, prompt string, reported int) resultEvent {
	return resultEvent{resultFields: r.fields(valueSuccess, false, prompt, text, reported), Result: text}
}

func (r *replay) failure(text, prompt string) failedResultEvent {
	return failedResultEvent{resultFields: r.fields(valueErrorDuringExecute, true, prompt, text, 0), Errors: []string{text}}
}

func writeJSON(out io.Writer, event any) error {
	encoded, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("cannot encode an event: %w", err)
	}
	return writeLine(out, string(encoded))
}

func writeLine(out io.Writer, line string) error {
	_, err := fmt.Fprintln(out, line)
	return err
}

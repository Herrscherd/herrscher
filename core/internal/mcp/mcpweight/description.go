package mcpweight

import (
	"encoding/json"
	"strings"
	"unicode"
)

const maxDescriptionRunes = 200

type listing struct {
	tools       []json.RawMessage
	description string
}

type serverInfo struct {
	Name        string `json:"name"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

type initializeResult struct {
	ServerInfo serverInfo `json:"serverInfo"`
}

func describeServer(initialized json.RawMessage) string {
	var result initializeResult
	if json.Unmarshal(initialized, &result) != nil {
		return ""
	}
	info := result.ServerInfo
	if info.Description != "" {
		return cleanDescription(info.Description)
	}
	if info.Title != "" && info.Title != info.Name {
		return cleanDescription(info.Title)
	}
	return ""
}

func cleanDescription(text string) string {
	spaced := strings.Map(func(char rune) rune {
		if unicode.IsControl(char) {
			return ' '
		}
		return char
	}, text)
	collapsed := strings.Join(strings.Fields(spaced), " ")
	runes := []rune(collapsed)
	if len(runes) > maxDescriptionRunes {
		return string(runes[:maxDescriptionRunes])
	}
	return collapsed
}

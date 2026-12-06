package main

import (
	"errors"
	"fmt"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
)

type reason uint8

const (
	reasonUnknown reason = iota
	programmerError
	technicalWrap
	keyedSentinel
	internalSentinel
	wireValue
	modelContext
)

type shape uint8

const (
	shapeOther shape = iota
	shapeSentinel
	shapeError
	shapeStatus
	shapeModel
)

var (
	errUnknownReason = errors.New("unknown exemption reason")
	errWrapNotFormat = errors.New("a technical wrap ends with the wrapped error")
)

func (why reason) known() bool {
	switch why {
	case programmerError, technicalWrap, keyedSentinel, internalSentinel, wireValue, modelContext:
		return true
	case reasonUnknown:
		return false
	}
	return false
}

func (why reason) admits(kind shape) bool {
	switch why {
	case programmerError:
		return kind == shapeSentinel || kind == shapeError
	case technicalWrap:
		return kind == shapeError
	case keyedSentinel, internalSentinel:
		return kind == shapeSentinel
	case wireValue:
		return kind == shapeStatus
	case modelContext:
		return kind == shapeModel
	case reasonUnknown:
		return false
	}
	return false
}

type exemption struct {
	directory string
	file      string
	text      string
	why       reason
}

const (
	cliDirectory        = "core/cli"
	managerDirectory    = "core/internal/manager"
	cliRegistry         = "registry.go"
	tuiDirectory        = "plugins/terminal/tui"
	imageDecodeFile     = "image_decode.go"
	imageFetchFile      = "image_fetch.go"
	membenchDirectory   = "tools/membench"
	contextabDirectory  = "tools/contextab"
	catalogFile         = "catalog.go"
	runnerFile          = "runner.go"
	configFile          = "config.go"
	aliveFile           = "alive_unix.go"
	reportFile          = "report.go"
	mainFile            = "main.go"
	handoffFile         = "handoff.go"
	accountFallbackFile = "account_fallback.go"
)

func exemptions() []exemption {
	return []exemption{
		{directory: cliDirectory, file: cliRegistry, text: "cli: command with empty path", why: programmerError},
		{directory: cliDirectory, file: cliRegistry, text: "cli: duplicate command", why: programmerError},
		{directory: cliDirectory, file: cliRegistry, text: "command %q: %w", why: programmerError},
		{directory: cliDirectory, file: cliRegistry, text: "param %q: %w", why: programmerError},
		{directory: tuiDirectory, file: imageDecodeFile, text: "read image header: %w", why: technicalWrap},
		{directory: tuiDirectory, file: imageDecodeFile, text: "decode image: %w", why: technicalWrap},
		{directory: tuiDirectory, file: imageDecodeFile, text: "encode png: %w", why: technicalWrap},
		{directory: tuiDirectory, file: imageFetchFile, text: "parse image url: %w", why: technicalWrap},
		{directory: tuiDirectory, file: imageFetchFile, text: "image url scheme %q %w", why: technicalWrap},
		{directory: tuiDirectory, file: imageFetchFile, text: "image url %q %w", why: technicalWrap},
		{directory: tuiDirectory, file: imageFetchFile, text: "image host %s %w", why: technicalWrap},
		{directory: tuiDirectory, file: imageFetchFile, text: "fetch %s: %w", why: technicalWrap},
		{directory: managerDirectory, file: handoffFile, text: "[Conversation resumed after a model change. Context of the earlier thread below; continue it.]\n", why: modelContext},
		{directory: managerDirectory, file: handoffFile, text: "(%d earlier turns elided)\n", why: modelContext},
		{directory: managerDirectory, file: accountFallbackFile, text: "account spent", why: keyedSentinel},
		{directory: managerDirectory, file: accountFallbackFile, text: "account expired", why: keyedSentinel},
		{directory: membenchDirectory, file: catalogFile, text: "membench: message key not declared", why: internalSentinel},
		{directory: membenchDirectory, file: catalogFile, text: "membench: message params do not match the key", why: internalSentinel},
		{directory: membenchDirectory, file: catalogFile, text: "membench locales", why: internalSentinel},
		{directory: membenchDirectory, file: runnerFile, text: "membench: spend ceiling reached", why: internalSentinel},
		{directory: membenchDirectory, file: runnerFile, text: "membench: run canceled", why: internalSentinel},
		{directory: membenchDirectory, file: runnerFile, text: "membench: run output exceeds the cap", why: internalSentinel},
		{directory: membenchDirectory, file: configFile, text: "membench: usage requested", why: internalSentinel},
		{directory: membenchDirectory, file: aliveFile, text: "malformed process stat", why: internalSentinel},
		{directory: membenchDirectory, file: reportFile, text: "partial", why: wireValue},
		{directory: membenchDirectory, file: reportFile, text: "interrupted", why: wireValue},
		{directory: membenchDirectory, file: mainFile, text: "failed", why: wireValue},
		{directory: contextabDirectory, file: catalogFile, text: "contextab: message key not declared", why: internalSentinel},
		{directory: contextabDirectory, file: catalogFile, text: "contextab: message params do not match the key", why: internalSentinel},
		{directory: contextabDirectory, file: catalogFile, text: "contextab locales", why: internalSentinel},
	}
}

func validateExemptions(list []exemption) error {
	for _, entry := range list {
		if !entry.why.known() {
			return fmt.Errorf("exemption %q: %w", entry.text, errUnknownReason)
		}
		if entry.why == technicalWrap && !strings.HasSuffix(entry.text, "%w") {
			return fmt.Errorf("exemption %q: %w", entry.text, errWrapNotFormat)
		}
	}
	return nil
}

func isExempt(position token.Position, text string, kind shape) bool {
	slashed := filepath.ToSlash(position.Filename)
	return slices.ContainsFunc(exemptions(), func(entry exemption) bool {
		suffix := entry.directory + "/" + entry.file
		return entry.text == text && entry.why.admits(kind) && (slashed == suffix || strings.HasSuffix(slashed, "/"+suffix))
	})
}

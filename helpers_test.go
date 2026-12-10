package main

import (
	"io"
	"log/slog"
	"os"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
)

func testLang() i18n.Language { return i18n.English }

func testMessages() *clitext.Messages { return clitext.NewMessages() }

func testTranslator() *clitext.Translator {
	return testMessages().For(testLang())
}

func closeQuietly(c io.Closer) {
	if err := c.Close(); err != nil {
		slog.Debug("close", "err", err)
	}
}

func mustReadFile(tb testing.TB, name string) []byte {
	tb.Helper()
	b, err := os.ReadFile(name)
	if err != nil {
		tb.Fatal(err)
	}
	return b
}

func mustReadDir(tb testing.TB, name string) []os.DirEntry {
	tb.Helper()
	entries, err := os.ReadDir(name)
	if err != nil {
		tb.Fatal(err)
	}
	return entries
}

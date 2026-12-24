package vaultcmd

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"

	"golang.org/x/term"

	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
)

const (
	maxSecretBytes = 64 << 10
	ctrlC          = 0x03
)

// Console is where the operator types a secret. Prompt receives the question when In is a terminal, which then shows nothing of what is typed.
type Console struct {
	In     io.Reader
	Prompt io.Writer
}

// StandardConsole returns the console of this process.
func StandardConsole() Console {
	return Console{In: os.Stdin, Prompt: os.Stderr}
}

// Read returns the secret typed on the first line, without its line break, and fails in the words of lang.
func (c Console) Read(messages *clitext.Messages, lang i18n.Language) (string, error) {
	if console, ok := c.In.(*os.File); ok && term.IsTerminal(int(console.Fd())) {
		return c.readHidden(messages, lang, console)
	}
	secret, err := readBoundedLine(c.In, maxSecretBytes)
	switch {
	case errors.Is(err, bufio.ErrTooLong):
		return "", messages.Failure(lang, bufio.ErrTooLong, clitext.HostVaultValueTooLarge, nil)
	case err != nil:
		return "", messages.Failure(lang, err, clitext.HostVaultValueRead, nil)
	}
	return string(secret), nil
}

func (c Console) readHidden(messages *clitext.Messages, lang i18n.Language, console *os.File) (string, error) {
	prompt, err := messages.Text(lang, clitext.HostVaultValuePrompt, nil)
	if err != nil {
		return "", err
	}
	if _, err := io.WriteString(c.Prompt, prompt); err != nil {
		return "", err
	}
	secret, readErr := readTerminalLine(console)
	if _, newlineErr := io.WriteString(c.Prompt, "\n"); newlineErr != nil {
		return "", errors.Join(readErr, newlineErr)
	}
	switch {
	case errors.Is(readErr, bufio.ErrTooLong):
		return "", messages.Failure(lang, bufio.ErrTooLong, clitext.HostVaultValueTooLarge, nil)
	case readErr != nil:
		return "", messages.Failure(lang, readErr, clitext.HostVaultValueRead, nil)
	}
	return string(secret), nil
}

func readTerminalLine(console *os.File) ([]byte, error) {
	descriptor := int(console.Fd())
	state, err := term.MakeRaw(descriptor)
	if err != nil {
		return nil, err
	}
	secret, readErr := readBoundedLine(console, maxSecretBytes)
	return secret, errors.Join(readErr, term.Restore(descriptor, state))
}

func readBoundedLine(reader io.Reader, limit int) ([]byte, error) {
	var line []byte
	var one [1]byte
	for {
		count, err := reader.Read(one[:])
		if count == 1 {
			switch one[0] {
			case '\n', '\r':
				return line, nil
			case ctrlC:
				return nil, context.Canceled
			}
			if len(line) == limit {
				return nil, errors.Join(bufio.ErrTooLong, discardLine(reader))
			}
			line = append(line, one[0])
		}
		if errors.Is(err, io.EOF) {
			return line, nil
		}
		if err != nil {
			return nil, err
		}
	}
}

func discardLine(reader io.Reader) error {
	var one [1]byte
	for {
		count, err := reader.Read(one[:])
		if count == 1 && (one[0] == '\n' || one[0] == '\r' || one[0] == ctrlC) {
			return nil
		}
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
	}
}

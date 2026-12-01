package main

import (
	"bufio"
	"errors"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/host"
)

func loadEnvFile(messages *clitext.Messages, path string, lang i18n.Language) error {
	defer hideGatewayKeys()
	file, err := os.Open(filepath.Clean(path))
	if errors.Is(err, fs.ErrNotExist) {
		return renderError(messages, lang, err, clitext.EnvFileMissing, clitext.Params{clitext.ParamPath: path})
	}
	if err != nil {
		return renderError(messages, lang, err, clitext.EnvOpenFailed, clitext.Params{clitext.ParamErr: err.Error()})
	}
	return errors.Join(scanEnvFile(messages, file, lang), file.Close())
}

func loadOptionalEnvFile(messages *clitext.Messages, path string, lang i18n.Language) error {
	if _, err := os.Stat(filepath.Clean(path)); errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return loadEnvFile(messages, path, lang)
}

func scanEnvFile(messages *clitext.Messages, r io.Reader, lang i18n.Language) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, envLineInitial), envLineLimit)
	for scanner.Scan() {
		key, val, ok := parseEnvLine(scanner.Text())
		if !ok {
			continue
		}
		if _, set := os.LookupEnv(key); set {
			continue
		}
		if err := os.Setenv(key, unquoteEnv(val)); err != nil {
			return renderError(messages, lang, err, clitext.EnvSetFailed, clitext.Params{clitext.ParamKey: key, clitext.ParamErr: err.Error()})
		}
	}
	if err := scanner.Err(); err != nil {
		return renderError(messages, lang, err, clitext.EnvReadFailed, clitext.Params{clitext.ParamErr: err.Error()})
	}
	return nil
}

func parseEnvLine(raw string) (string, string, bool) {
	line := strings.TrimSpace(raw)
	if line == "" || strings.HasPrefix(line, "#") {
		return "", "", false
	}
	if rest, isExport := strings.CutPrefix(line, "export"); isExport && rest != "" && (rest[0] == ' ' || rest[0] == '\t') {
		line = strings.TrimSpace(rest)
	}
	key, val, found := strings.Cut(line, "=")
	key = strings.TrimSpace(key)
	return key, strings.TrimSpace(val), found && key != ""
}

func hideGatewayKeys() { host.CaptureGatewayConfig(contracts.Default.Gateways()) }

func unquoteEnv(raw string) string {
	if len(raw) >= quotedMinLen {
		if c := raw[0]; (c == '"' || c == '\'') && raw[len(raw)-1] == c {
			return raw[1 : len(raw)-1]
		}
	}
	return raw
}

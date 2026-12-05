package main

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/vault"
)

var errLegacyEnvSecret = errors.New("a secret is still written in the env file, which the daemon refuses to read")

func loadEnvFile(ctx context.Context, messages *clitext.Messages, path string, lang i18n.Language) error {
	defer hideGatewayKeys()
	if err := loadVaultEnv(ctx, messages, lang); err != nil {
		return err
	}
	file, err := os.Open(filepath.Clean(path))
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return renderError(messages, lang, err, clitext.EnvOpenFailed, clitext.Params{clitext.ParamErr: err.Error()})
	}
	return errors.Join(scanEnvFile(messages, file, path, lang), file.Close())
}

func loadVaultEnv(ctx context.Context, messages *clitext.Messages, lang i18n.Language) error {
	vars, err := vault.EnvVars(ctx, vault.DefaultDir())
	if err != nil {
		return renderError(messages, lang, err, clitext.EnvVaultRead, clitext.Params{clitext.ParamErr: err.Error()})
	}
	for key, value := range vars {
		if _, set := os.LookupEnv(key); set {
			continue
		}
		if err := os.Setenv(key, value); err != nil {
			return renderError(messages, lang, err, clitext.EnvSetFailed, clitext.Params{clitext.ParamKey: key, clitext.ParamErr: err.Error()})
		}
	}
	return nil
}

type envLine struct {
	key string
	val string
}

func scanEnvFile(messages *clitext.Messages, r io.Reader, path string, lang i18n.Language) error {
	lines, err := readEnvLines(messages, r, lang)
	if err != nil {
		return err
	}
	for _, line := range lines {
		value := unquoteEnv(line.val)
		if value != "" && vault.IsSecretEnvValue(line.key, value) {
			return renderError(messages, lang, errLegacyEnvSecret, clitext.EnvLegacyLine, clitext.Params{clitext.ParamKey: line.key, clitext.ParamPath: path})
		}
	}
	for _, line := range lines {
		if _, set := os.LookupEnv(line.key); set {
			continue
		}
		if err := os.Setenv(line.key, unquoteEnv(line.val)); err != nil {
			return renderError(messages, lang, err, clitext.EnvSetFailed, clitext.Params{clitext.ParamKey: line.key, clitext.ParamErr: err.Error()})
		}
	}
	return nil
}

func readEnvLines(messages *clitext.Messages, reader io.Reader, lang i18n.Language) ([]envLine, error) {
	var lines []envLine
	scanner := bufio.NewScanner(reader)
	scanner.Buffer(make([]byte, 0, envLineInitial), envLineLimit)
	for scanner.Scan() {
		key, val, ok := parseEnvLine(scanner.Text())
		if ok {
			lines = append(lines, envLine{key: key, val: val})
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, renderError(messages, lang, err, clitext.EnvReadFailed, clitext.Params{clitext.ParamErr: err.Error()})
	}
	return lines, nil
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

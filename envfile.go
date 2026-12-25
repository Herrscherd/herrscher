package main

import (
	"bufio"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/envfile"
	"github.com/Herrscherd/herrscher/core/host"
	"github.com/Herrscherd/herrscher/core/vault"
)

const (
	envFileVar      = "HERRSCHER_ENV_FILE"
	implicitEnvFile = ".env"
)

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
		return renderCaused(messages, lang, err, clitext.EnvOpenFailed, clitext.Params{})
	}
	return errors.Join(scanEnvFile(messages, file, lang), file.Close())
}

func loadVaultEnv(ctx context.Context, messages *clitext.Messages, lang i18n.Language) error {
	vars, err := vault.EnvVars(ctx, vault.DefaultDir())
	if err != nil {
		return renderCaused(messages, lang, err, clitext.EnvVaultRead, clitext.Params{})
	}
	for key, value := range vars {
		if _, set := os.LookupEnv(key); set {
			continue
		}
		if err := os.Setenv(key, value); err != nil {
			return renderCaused(messages, lang, err, clitext.EnvSetFailed, clitext.Params{clitext.ParamKey: key})
		}
	}
	return nil
}

func scanEnvFile(messages *clitext.Messages, r io.Reader, lang i18n.Language) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, envLineInitial), envfile.LineMax)
	for scanner.Scan() {
		entry, sets := envfile.ParseLine(scanner.Text())
		if !sets {
			continue
		}
		if _, set := os.LookupEnv(entry.Key); set {
			continue
		}
		if err := os.Setenv(entry.Key, entry.Value); err != nil {
			return renderCaused(messages, lang, err, clitext.EnvSetFailed, clitext.Params{clitext.ParamKey: entry.Key})
		}
	}
	if err := scanner.Err(); err != nil {
		return renderCaused(messages, lang, err, clitext.EnvReadFailed, clitext.Params{})
	}
	return nil
}

func hideGatewayKeys() { host.CaptureGatewayConfig(contracts.Default.Gateways()) }

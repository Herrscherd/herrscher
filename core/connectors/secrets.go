package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/vault"
)

const secretsFile = "secrets.json"

// ErrLegacySecrets reports a plaintext connector secrets file of an earlier version, which a start refuses to read.
var ErrLegacySecrets = errors.New("plaintext connector secrets file from an earlier version is still in the state directory")

// LegacySecretsError names the plaintext connector secrets file of a family that a start refuses to read.
type LegacySecretsError struct {
	Path   string
	Family string
}

// Error names the file the start refuses to read.
func (e LegacySecretsError) Error() string {
	return ErrLegacySecrets.Error() + ": " + e.Path
}

// Unwrap returns ErrLegacySecrets, so a caller matches its sentinel.
func (e LegacySecretsError) Unwrap() error {
	return ErrLegacySecrets
}

// CheckLegacySecrets refuses a state directory where a family still keeps the plaintext secrets.json of an earlier version, with LegacySecretsError. Nothing is read from it, moved or deleted.
func CheckLegacySecrets(partDir string) error {
	entries, err := os.ReadDir(partDir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("inspect connector secrets: %w", err)
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		path := filepath.Join(partDir, entry.Name(), secretsFile)
		if _, statErr := os.Lstat(path); statErr == nil {
			return LegacySecretsError{Path: path, Family: strings.TrimSuffix(entry.Name(), "s")}
		} else if !errors.Is(statErr, fs.ErrNotExist) {
			return fmt.Errorf("inspect connector secrets: %w", statErr)
		}
	}
	return nil
}

// OperatorPostsFile is the ledger of the posts a sign in made for the
// operator alone, kept beside the catalogue of each family.
const OperatorPostsFile = "operator-posts.json"

// CorruptSuffix ends the name a host file of the directory is set aside under
// when it cannot be read.
const CorruptSuffix = ".corrupt"

// ErrFamilyFile reports a family whose catalogue or lock would take the name
// of a file the host keeps beside them, such as the family secret, whose
// catalogue secrets.json would be the secret store.
var ErrFamilyFile = errors.New("the family names its catalogue like a file the host keeps beside it")

func hostFiles() []string {
	return []string{secretsFile, journalDir, OperatorPostsFile, OperatorPostsFile + CorruptSuffix}
}

// ErrFamilyDir reports a family whose directory beside the daemon's state
// would take the name of a file or a directory the host already keeps there,
// such as the family transcript, whose directory would be transcripts.
var ErrFamilyDir = errors.New("the family names its directory like one the host keeps beside its state")

// CheckFamilyDir refuses a family whose directory, under partDir, would be one
// of neighbours, the files and directories the host keeps beside its state,
// with ErrFamilyDir.
func CheckFamilyDir(partDir, family string, neighbours []string) error {
	if slices.Contains(neighbours, DirOf(partDir, family)) {
		return ErrFamilyDir
	}
	return nil
}

// CheckFamilyFiles refuses a family whose catalogue or lock file would take
// the name of a file the host keeps in the directory of the family, with
// ErrFamilyFile.
func CheckFamilyFiles(family string) error {
	catalog := Open("", family)
	for _, own := range []string{filepath.Base(catalog.file()), family + catalogLockSuffix} {
		if slices.Contains(hostFiles(), own) {
			return ErrFamilyFile
		}
	}
	return nil
}

const secretKind = "connector"

func (c Catalog) secretEntry(name string) string {
	return "connector." + c.family + "." + name
}

func (c Catalog) loadSecret(ctx context.Context, name string) (json.RawMessage, bool, error) {
	opened, err := vault.Open(ctx, c.vaultDir)
	if err != nil {
		return nil, false, err
	}
	value, err := opened.Value(c.secretEntry(name))
	if errors.Is(err, vault.ErrNotFound) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	return json.RawMessage(value), true, nil
}

func (c Catalog) saveSecret(ctx context.Context, name string, entry json.RawMessage) error {
	return vault.Edit(ctx, c.vaultDir, true, func(opened *vault.Vault) error {
		return opened.Set(c.secretEntry(name), secretKind, string(entry))
	})
}

func (c Catalog) forgetSecret(ctx context.Context, name string) error {
	return vault.Edit(ctx, c.vaultDir, false, func(opened *vault.Vault) error {
		if err := opened.Remove(c.secretEntry(name)); err != nil && !errors.Is(err, vault.ErrNotFound) {
			return err
		}
		return nil
	})
}

func secretsOf(entry json.RawMessage, sole string) (map[string]string, error) {
	var alone string
	if json.Unmarshal(entry, &alone) == nil {
		return map[string]string{sole: alone}, nil
	}
	keyed := make(map[string]string)
	if err := json.Unmarshal(entry, &keyed); err != nil {
		return nil, err
	}
	return keyed, nil
}

func encodedSecrets(secrets map[string]string, sole string) (json.RawMessage, error) {
	if value, alone := secrets[sole]; alone && len(secrets) == 1 && sole != "" {
		return json.Marshal(value)
	}
	return json.Marshal(secrets)
}

func (c Catalog) storeSecrets(ctx context.Context, name string, secrets map[string]string, sole string) error {
	entry, err := encodedSecrets(secrets, sole)
	if err != nil {
		return err
	}
	return c.saveSecret(ctx, name, entry)
}

type instanceSecrets struct {
	catalog Catalog
	name    string
	sole    string
}

func (s instanceSecrets) Secret(ctx context.Context, key string) (contracts.ConnectorSecret, error) {
	entry, held, err := s.catalog.loadSecret(ctx, s.name)
	if err != nil {
		return contracts.ConnectorSecret{}, err
	}
	if !held {
		return contracts.ConnectorSecret{}, contracts.ErrConnectorSecretMissing
	}
	secrets, err := secretsOf(entry, s.sole)
	if err != nil {
		return contracts.ConnectorSecret{}, err
	}
	value, held := secrets[key]
	if !held || key == "" {
		return contracts.ConnectorSecret{}, contracts.ErrConnectorSecretMissing
	}
	return contracts.NewConnectorSecret(value)
}

func (s instanceSecrets) Replace(ctx context.Context, key string, secret contracts.ConnectorSecret) error {
	release, err := s.catalog.hold(ctx)
	if err != nil {
		return err
	}
	defer release()
	entry, held, err := s.catalog.loadSecret(ctx, s.name)
	if err != nil {
		return err
	}
	secrets := make(map[string]string)
	if held {
		if secrets, err = secretsOf(entry, s.sole); err != nil {
			return err
		}
	}
	secrets[key] = secret.Reveal()
	return s.catalog.storeSecrets(ctx, s.name, secrets, s.sole)
}

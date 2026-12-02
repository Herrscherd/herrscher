package connectors

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/internal/atomicfile"
)

const secretsFile = "secrets.json"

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

type storedSecrets map[string]json.RawMessage

func (c Catalog) loadSecrets() (storedSecrets, error) {
	raw, err := os.ReadFile(filepath.Join(c.dir, secretsFile))
	if errors.Is(err, fs.ErrNotExist) {
		return make(storedSecrets), nil
	}
	if err != nil {
		return nil, err
	}
	stored := make(storedSecrets)
	if err := json.Unmarshal(raw, &stored); err != nil {
		return nil, err
	}
	return stored, nil
}

func (c Catalog) saveSecrets(stored storedSecrets) error {
	raw, err := json.Marshal(stored)
	if err != nil {
		return err
	}
	return atomicfile.Write(filepath.Join(c.dir, secretsFile), raw, fileMode)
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

func (c Catalog) storeSecrets(name string, secrets map[string]string, sole string) error {
	stored, err := c.loadSecrets()
	if err != nil {
		return err
	}
	entry, err := encodedSecrets(secrets, sole)
	if err != nil {
		return err
	}
	stored[name] = entry
	return c.saveSecrets(stored)
}

func (c Catalog) forgetSecrets(name string) error {
	stored, err := c.loadSecrets()
	if err != nil {
		return err
	}
	if _, ok := stored[name]; !ok {
		return nil
	}
	delete(stored, name)
	return c.saveSecrets(stored)
}

type instanceSecrets struct {
	catalog Catalog
	name    string
	sole    string
}

func (s instanceSecrets) Secret(_ context.Context, key string) (contracts.ConnectorSecret, error) {
	stored, err := s.catalog.loadSecrets()
	if err != nil {
		return contracts.ConnectorSecret{}, err
	}
	entry, held := stored[s.name]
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
	stored, err := s.catalog.loadSecrets()
	if err != nil {
		return err
	}
	secrets := make(map[string]string)
	if entry, held := stored[s.name]; held {
		if secrets, err = secretsOf(entry, s.sole); err != nil {
			return err
		}
	}
	secrets[key] = secret.Reveal()
	return s.catalog.storeSecrets(s.name, secrets, s.sole)
}

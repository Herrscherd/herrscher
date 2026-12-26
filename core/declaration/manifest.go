package declaration

import (
	contracts "github.com/Herrscherd/herrscher-contracts"
)

// ManifestFacts is the maker and the access a backend manifest declares.
type ManifestFacts struct {
	Maker  string
	Access string
}

// ReadManifestFacts returns the maker and the access of manifest when they pass [contracts.ValidateManifestFacts], and the refusal otherwise.
func ReadManifestFacts(manifest contracts.Manifest) (ManifestFacts, error) {
	if err := contracts.ValidateManifestFacts(manifest); err != nil {
		return ManifestFacts{}, err
	}
	return ManifestFacts{Maker: manifest.Maker, Access: string(manifest.Access)}, nil
}

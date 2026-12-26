package declaration

import (
	"errors"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

func TestReadManifestFactsReturnsTheMakerAndTheAccessOfAValidManifest(t *testing.T) {
	facts, err := ReadManifestFacts(contracts.Manifest{Kind: "cedar", Maker: "Cedar Labs", Access: contracts.AccessKey})
	if err != nil {
		t.Fatal(err)
	}
	if facts.Maker != "Cedar Labs" || facts.Access != string(contracts.AccessKey) {
		t.Fatalf("facts = %+v, want the maker and the access of the manifest", facts)
	}
}

func TestReadManifestFactsRefusesAnAccessModeOutOfTheClosedSet(t *testing.T) {
	_, err := ReadManifestFacts(contracts.Manifest{Kind: "cedar", Access: "gratis"})
	if !errors.Is(err, contracts.ErrManifestAccess) {
		t.Fatalf("err = %v, want ErrManifestAccess", err)
	}
}

func TestReadManifestFactsRefusesAMakerWithAControlCharacter(t *testing.T) {
	_, err := ReadManifestFacts(contracts.Manifest{Kind: "cedar", Maker: "Cedar\nLabs"})
	if !errors.Is(err, contracts.ErrManifestMaker) {
		t.Fatalf("err = %v, want ErrManifestMaker", err)
	}
}

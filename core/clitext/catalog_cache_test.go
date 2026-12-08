package clitext

import "testing"

func TestHostCatalogIsBuiltOnce(t *testing.T) {
	first, err := loadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	second, err := loadCatalog()
	if err != nil {
		t.Fatal(err)
	}
	if first == nil || second == nil {
		t.Fatal("loadCatalog returned no catalogue")
	}
	if first != second {
		t.Fatal("the host catalogue was built twice: loadCatalog must return the cached catalogue")
	}
}

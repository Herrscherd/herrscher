package modelcmd

import (
	"encoding/json"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/modelcatalog"
)

func TestModelsJSONSaysWhichModelIsDefaultAndWhoHidIt(t *testing.T) {
	listing := modelsListing{entries: []modelcatalog.Entry{
		{ModelSpec: contracts.ModelSpec{ID: "cedar-a", Default: true}, Vendor: "cedar"},
		{ModelSpec: contracts.ModelSpec{ID: "cedar-b", Hidden: true}, Vendor: "cedar", HiddenBy: modelcatalog.HiddenByVendor},
		{ModelSpec: contracts.ModelSpec{ID: "cedar-c", Hidden: true}, Vendor: "cedar", HiddenBy: modelcatalog.HiddenByUser},
	}}
	raw, err := json.Marshal(listing)
	if err != nil {
		t.Fatal(err)
	}
	var decoded struct {
		Models []map[string]any `json:"models"`
	}
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	first, second, third := decoded.Models[0], decoded.Models[1], decoded.Models[2]
	if first["default"] != true {
		t.Fatalf("default model JSON = %v, want default true", first)
	}
	if _, ok := first["hiddenBy"]; ok {
		t.Fatalf("visible model JSON = %v, want no hiddenBy", first)
	}
	if second["hiddenBy"] != "vendor" || third["hiddenBy"] != "user" {
		t.Fatalf("hiddenBy = %v and %v, want vendor and user", second["hiddenBy"], third["hiddenBy"])
	}
	if second["default"] != false {
		t.Fatalf("non default model JSON = %v, want default false", second)
	}
}

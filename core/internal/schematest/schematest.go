// Package schematest checks the output of the daemon against the committed protocol schema.
package schematest

import (
	"bytes"
	"encoding/json"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"

	"github.com/Herrscherd/herrscher-contracts/schema"
)

type document struct {
	ID string `json:"$id"`
}

// Validate fails the test when payload is not a value of the schema definition.
func Validate(t *testing.T, definition string, payload []byte) {
	t.Helper()
	if err := check(definition, payload); err != nil {
		t.Fatalf("%s refuses the output: %v\n%s", definition, err, payload)
	}
}

func check(definition string, payload []byte) error {
	var value any
	if err := json.Unmarshal(payload, &value); err != nil {
		return err
	}
	compiled, err := compile(definition)
	if err != nil {
		return err
	}
	return compiled.Validate(value)
}

func compile(definition string) (*jsonschema.Schema, error) {
	raw := schema.Protocol()
	var root document
	if err := json.Unmarshal(raw, &root); err != nil {
		return nil, err
	}
	doc, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
	if err != nil {
		return nil, err
	}
	compiler := jsonschema.NewCompiler()
	compiler.AssertContent()
	if err := compiler.AddResource(root.ID, doc); err != nil {
		return nil, err
	}
	return compiler.Compile(root.ID + "#/$defs/" + definition)
}

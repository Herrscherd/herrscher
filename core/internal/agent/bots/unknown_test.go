package bots

import (
	"errors"
	"slices"
	"testing"
)

func TestParseUnknownAdmitsIgnoreAndReadOnly(t *testing.T) {
	ignored, err := ParseUnknown("unknown", "ignore")
	if err != nil || ignored != UnknownIgnore {
		t.Fatalf("ignore = %v, %v", ignored, err)
	}
	read, err := ParseUnknown("unknown", "read")
	if err != nil || read != UnknownRead || !read.Reads() {
		t.Fatalf("read = %v, %v", read, err)
	}
	_, err = ParseUnknown("unknown", "shout")
	value, refused := errors.AsType[*ValueError](err)
	if !refused || value.Value != "shout" || !slices.Equal(value.Admitted, UnknownNames()) {
		t.Fatalf("shout = %v", err)
	}
}

func TestTheZeroUnknownIsIgnore(t *testing.T) {
	var rule Rule
	if rule.Unknown != UnknownIgnore || rule.Unknown.Reads() {
		t.Fatalf("zero rule unknown = %v", rule.Unknown)
	}
}

func TestDecodeKeepsTheUnknownWordAndRefusesAnotherOne(t *testing.T) {
	encoded, err := Rule{Active: true, Unknown: UnknownRead}.Encode()
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := Decode(encoded)
	if err != nil || decoded.Unknown != UnknownRead {
		t.Fatalf("round trip = %v, %v", decoded.Unknown, err)
	}
	if _, err := Decode([]byte(`{"active":true,"unknown":"shout"}`)); err == nil {
		t.Fatal("a file with an unknown word was read")
	}
	absent, err := Decode([]byte(`{"active":true}`))
	if err != nil || absent.Unknown != UnknownIgnore {
		t.Fatalf("absent = %v, %v", absent.Unknown, err)
	}
}

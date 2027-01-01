package vault

import (
	"errors"
	"testing"
)

func TestApplyLandsEveryWriteAndRemovalInOneCommit(t *testing.T) {
	v, dir := openWritable(t)
	if err := v.Set("forge", "token", sentinel); err != nil {
		t.Fatal(err)
	}
	renamed := EnvName("CHAT_BOT_TOKEN_REN")
	if err := v.Apply([]EntryWrite{{Name: renamed, Kind: EnvKind, Value: sentinel}}, []string{"forge"}); err != nil {
		t.Fatal(err)
	}
	values, err := Values(t.Context(), dir, []string{renamed, "forge"})
	if err != nil {
		t.Fatal(err)
	}
	if values[renamed] != sentinel {
		t.Fatalf("the written entry = %q, want the value", values[renamed])
	}
	if _, left := values["forge"]; left {
		t.Fatal("the removed entry must be gone")
	}
}

func TestApplyWritesNothingWhenARemovalIsMissing(t *testing.T) {
	v, dir := openWritable(t)
	err := v.Apply([]EntryWrite{{Name: "fresh", Kind: EnvKind, Value: sentinel}}, []string{"absent"})
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("err = %v, want ErrNotFound", err)
	}
	values, err := Values(t.Context(), dir, []string{"fresh"})
	if err != nil {
		t.Fatal(err)
	}
	if len(values) != 0 {
		t.Fatal("a refused Apply must not write any of its entries")
	}
}

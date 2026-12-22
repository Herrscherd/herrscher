// Package injectedtest compares the context parts a turn reports, whose counts are pointers and whose keys are slices.
package injectedtest

import (
	"slices"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

// Same reports whether got and want name the same parts, in the same order, with the same sizes, counts and keys.
func Same(got, want []contracts.InjectedPart) bool {
	return slices.EqualFunc(got, want, samePart)
}

func samePart(got, want contracts.InjectedPart) bool {
	return got.Part == want.Part && got.Tokens == want.Tokens && sameCount(got.Items, want.Items) && slices.Equal(got.Keys, want.Keys)
}

func sameCount(got, want *int) bool {
	if got == nil || want == nil {
		return got == want
	}
	return *got == *want
}

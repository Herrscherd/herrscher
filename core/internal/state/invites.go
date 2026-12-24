package state

import (
	"slices"
	"time"
)

func dropExpired[T any](items []T, expiry func(T) time.Time, now time.Time) []T {
	return slices.DeleteFunc(slices.Clone(items), func(item T) bool { return !now.Before(expiry(item)) })
}

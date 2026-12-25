package skillrepo

import (
	"errors"

	"github.com/Herrscherd/herrscher/core/internal/skilllibrary"
)

// Fault is the stable code of the reason a followed repository could not be checked. It is what the library keeps, so it never changes with the wording of a message.
type Fault string

// Fault values name each reason a followed repository could not be checked.
const (
	FaultOrigin    Fault = "origin"
	FaultRef       Fault = "ref"
	FaultPath      Fault = "path"
	FaultRelative  Fault = "relative"
	FaultLarge     Fault = "large"
	FaultCheckout  Fault = "checkout"
	FaultDuplicate Fault = "duplicate"
	FaultLimit     Fault = "limit"
	FaultUnknown   Fault = "unknown"
	FaultBusy      Fault = "busy"
	FaultSkipped   Fault = "skipped"
	FaultStorage   Fault = "storage"
)

type faultMapping struct {
	cause error
	fault Fault
}

func faultMappings() []faultMapping {
	return []faultMapping{
		{ErrOriginRefused, FaultOrigin},
		{ErrRefRefused, FaultRef},
		{ErrPathRefused, FaultPath},
		{ErrLocalRelative, FaultRelative},
		{ErrRepoTooLarge, FaultLarge},
		{ErrCheckout, FaultCheckout},
		{skilllibrary.ErrDuplicateFollow, FaultDuplicate},
		{skilllibrary.ErrTooManyFollows, FaultLimit},
		{skilllibrary.ErrTooManyFollowedSkills, FaultLimit},
		{skilllibrary.ErrUnknownFollow, FaultUnknown},
		{ErrBusy, FaultBusy},
		{ErrNotRechecked, FaultSkipped},
	}
}

// FaultOf returns the code of the reason err refused a check, and FaultStorage for a reason that is not one of the known ones.
func FaultOf(err error) Fault {
	for _, mapping := range faultMappings() {
		if errors.Is(err, mapping.cause) {
			return mapping.fault
		}
	}
	return FaultStorage
}

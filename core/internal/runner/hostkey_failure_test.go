package runner

import (
	"errors"
	"testing"
)

func TestAHostOfferingNoSupportedKeyTypeIsRefusedWithATypedError(t *testing.T) {
	stderr := "Unable to negotiate with 10.0.0.7 port 22: no matching host key type found. Their offer: ecdsa-sha2-nistp256"
	if err := scanFailure(stderr, nil); !errors.Is(err, ErrHostKeyTypeUnsupported) {
		t.Fatalf("a host offering only ECDSA = %v, want ErrHostKeyTypeUnsupported", err)
	}
}

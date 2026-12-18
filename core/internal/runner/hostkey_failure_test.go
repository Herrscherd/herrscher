package runner

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestAHostOfferingNoSupportedKeyTypeIsRefusedWithATypedError(t *testing.T) {
	stderr := "Unable to negotiate with 10.0.0.7 port 22: no matching host key type found. Their offer: ecdsa-sha2-nistp256"
	if err := scanFailure(context.Background(), stderr, nil); !errors.Is(err, ErrHostKeyTypeUnsupported) {
		t.Fatalf("a host offering only ECDSA = %v, want ErrHostKeyTypeUnsupported", err)
	}
}

func TestAScanCutByItsDeadlineKeepsTheDeadlineInTheChain(t *testing.T) {
	ctx, cancel := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancel()
	err := scanFailure(ctx, "", errors.New("signal: killed"))
	if !errors.Is(err, ErrHostKeyUnreadable) || !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("a scan cut by its deadline = %v, want ErrHostKeyUnreadable wrapping context.DeadlineExceeded", err)
	}
}

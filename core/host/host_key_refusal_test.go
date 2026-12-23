package host

import (
	"errors"
	"fmt"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"

	"github.com/Herrscherd/herrscher/core/internal/runner"
)

func TestHostAddRefusesAnRSAKeyThatIsTooShort(t *testing.T) {
	err := hostKeyStrengthFailure("build1", fmt.Errorf("%w: 2048 bits", runner.ErrRSAKeyTooShort))
	notice := noticeFromError(t, err)
	if notice.Code != contracts.CodeHostKeyWeak {
		t.Fatalf("a short RSA key must be refused as weak, got %v", notice.Code)
	}
	if len(notice.Args) != 1 || notice.Args[0].Name() != "Host" {
		t.Fatalf("a weak key notice carries only the host, got %v", notice.Args)
	}
}

func TestHostAddDoesNotRefuseAKeyLengthCheckThatFailed(t *testing.T) {
	cause := fmt.Errorf("%w: boom", runner.ErrHostKeyUnreadable)
	err := hostKeyStrengthFailure("build1", cause)
	if !errors.Is(err, cause) {
		t.Fatalf("a failed key length check must surface its own cause, got %v", err)
	}
	if _, ok := noticeOf(err); ok {
		t.Fatal("a failed key length check must not become a key refusal notice")
	}
}

func TestHostAddRefusesAGivenKeyWithoutTheSHA256Prefix(t *testing.T) {
	err := givenKeyFailure("build1", "abc", errHostKeyFormat)
	notice := noticeFromError(t, err)
	if notice.Code != contracts.CodeInvalidValue {
		t.Fatalf("a key without the SHA256 prefix is an invalid value, got %v", notice.Code)
	}
	if len(notice.Args) != 2 || notice.Args[0].Name() != "Field" || notice.Args[1].Name() != "Value" {
		t.Fatalf("an invalid key value names its field and value, got %v", notice.Args)
	}
}

func TestHostAddRefusesAGivenKeyThatDoesNotMatch(t *testing.T) {
	err := givenKeyFailure("build1", "SHA256:xyz", errHostKeyMismatch)
	notice := noticeFromError(t, err)
	if notice.Code != contracts.CodeHostKeyMismatch {
		t.Fatalf("a key that does not match is a mismatch, got %v", notice.Code)
	}
	if len(notice.Args) != 1 || notice.Args[0].Name() != "Host" {
		t.Fatalf("a mismatch notice carries only the host, got %v", notice.Args)
	}
}

func noticeFromError(t *testing.T, err error) contracts.Notice {
	t.Helper()
	notice, ok := noticeOf(err)
	if !ok {
		t.Fatalf("the error %v carries no notice", err)
	}
	return notice
}

func noticeOf(err error) (contracts.Notice, bool) {
	var provider interface{ Notice() contracts.Notice }
	if !errors.As(err, &provider) {
		return contracts.Notice{}, false
	}
	return provider.Notice(), true
}

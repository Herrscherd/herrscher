package connectors

import (
	"context"
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/connectors/connectorstest"
)

var (
	errPostUnconfirmed = errors.New("the post was not confirmed")
	errOwnershipLost   = errors.New("the ownership was not recorded")
)

type fakeOperator struct {
	sendErr   error
	stays     bool
	links     []SignInLink
	withdrawn int
	left      []string
}

func (*fakeOperator) Reaches(string) bool { return true }

func (*fakeOperator) Ready() error { return nil }

func (o *fakeOperator) SendLink(_ context.Context, _ string, link SignInLink) (Withdrawal, error) {
	o.links = append(o.links, link)
	return func(context.Context) bool {
		o.withdrawn++
		return !o.stays
	}, o.sendErr
}

func (o *fakeOperator) LinkStays(_ context.Context, _, instance string) {
	o.left = append(o.left, instance)
}

func (*fakeOperator) Ask(string, AddRequest) error { return nil }

func (*fakeOperator) Texts(string) func(string, map[string]any) string {
	return func(key string, _ map[string]any) string { return key }
}

type fakeOwnership struct {
	claimErr error
}

func (fakeOwnership) CheckNew(Caller, string) error { return nil }

func (o fakeOwnership) Claim(Caller, string, bool) error { return o.claimErr }

func enrolBox(t *testing.T, service Service, operator OperatorChannel, ownership Ownership, kind string) error {
	t.Helper()
	caller := Caller{Session: "s1", Incarnation: "inc_s1"}
	_, err := NewEnrolment(service, operator, ownership).Enrol(t.Context(), caller, AddForm{Name: "box", Kind: kind, Agents: "read"})
	return err
}

func TestALinkTheOperatorNeverGotEndsTheSignInWithItsOwnCause(t *testing.T) {
	for _, stays := range []bool{false, true} {
		provider := newFakeOAuthProvider(t)
		fake := connectorstest.New(t, "alpha")
		fake.UseOAuth(provider.endpoint())
		service := NewService(Open(t.TempDir(), "alpha"), fake.Connector()).WithTokenStore(newMemoryTokens())
		operator := &fakeOperator{sendErr: errPostUnconfirmed, stays: stays}
		err := enrolBox(t, service, operator, fakeOwnership{}, connectorstest.KindOAuth)
		if !errors.Is(err, errPostUnconfirmed) {
			t.Fatalf("Enrol = %v, want the cause the operator channel gave", err)
		}
		if len(operator.links) != 1 || !operator.links[0].Browser || operator.withdrawn != 1 {
			t.Fatalf("links = %+v withdrawn %d time(s), want one browser link withdrawn once", operator.links, operator.withdrawn)
		}
		if told := len(operator.left) == 1; told != stays {
			t.Fatalf("the operator was told of %v left behind, want it told %v", operator.left, stays)
		}
	}
}

func TestAnInstanceWhoseOwnerIsNotRecordedIsTakenBack(t *testing.T) {
	service := NewService(Open(t.TempDir(), "alpha"), connectorstest.New(t, "alpha").Connector())
	err := enrolBox(t, service, &fakeOperator{}, fakeOwnership{claimErr: errOwnershipLost}, connectorstest.KindLinked)
	if !errors.Is(err, errOwnershipLost) {
		t.Fatalf("Enrol = %v, want the ownership failure", err)
	}
	if _, err := service.Catalog().Find("box"); err == nil {
		t.Fatal("the instance stayed in the catalogue without an owner")
	}
}

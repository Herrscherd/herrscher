package skilllibrary

import (
	"errors"
	"testing"
)

func TestASenderIsRefusedOnAPersonProposal(t *testing.T) {
	lib, _, by := seededProposalLibrary(t)
	_, _, err := lib.Propose(t.Context(), "demo", by, OriginPerson, Sender{Session: "lead"}, body("p"), "", nil)
	if !errors.Is(err, ErrInvalidSender) {
		t.Fatalf("person proposal with a session = %v, want ErrInvalidSender", err)
	}
}

func TestAnAgentNeedsItsSessionToBeNamed(t *testing.T) {
	lib, _, by := seededProposalLibrary(t)
	_, _, err := lib.Propose(t.Context(), "demo", by, OriginAgent, Sender{Agent: "scout"}, body("p"), "", nil)
	if !errors.Is(err, ErrInvalidSender) {
		t.Fatalf("agent without session = %v, want ErrInvalidSender", err)
	}
}

func TestAProposalFromASessionKeepsItsSenderOnDisk(t *testing.T) {
	lib, _, by := seededProposalLibrary(t)
	prop, _, err := lib.Propose(t.Context(), "demo", by, OriginAgent, Sender{Session: "lead", Agent: "scout"}, body("p"), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	read, err := lib.Proposal("demo", prop.ID)
	if err != nil {
		t.Fatal(err)
	}
	if read.Session != "lead" || read.Agent != "scout" {
		t.Fatalf("read proposal = session %q agent %q, want lead and scout", read.Session, read.Agent)
	}
}

func TestAProposalRecordWithAgentOnAPersonProposalIsCorrupt(t *testing.T) {
	var prop Proposal
	prop.Origin = OriginPerson
	prop.Agent = "scout"
	if err := prop.checkSender(); err == nil {
		t.Fatal("checkSender accepted an agent on a person proposal")
	}
}

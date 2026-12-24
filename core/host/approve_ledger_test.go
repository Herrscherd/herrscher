package host

import (
	"bytes"
	"io"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher/core/clitext"
)

type countingLedger struct {
	grants int
	err    error
}

func (l *countingLedger) RecordApproval(time.Time) error {
	l.grants++
	return l.err
}

const pendingApprovalID = "a1"

func pendingApprovalFor(table *approvalTable, answer chan approvalVerdict, deadline time.Time) {
	table.m[pendingApprovalID] = &pendingApproval{id: pendingApprovalID, deadline: deadline, answer: answer}
}

func TestSettleApprovalCountsAnAllow(t *testing.T) {
	ledger := &countingLedger{}
	table := newApprovalTableWithNoMountedLeaf(io.Discard).withLedger(ledger)
	pendingApprovalFor(table, make(chan approvalVerdict, 1), time.Now().Add(time.Hour))
	if !settleApproval(table, pendingApprovalID, approvalAnswer{scope: scopeOnce}) {
		t.Fatal("an answer to a pending approval must be delivered")
	}
	if ledger.grants != 1 {
		t.Fatalf("an allow must be counted once, got %d", ledger.grants)
	}
}

func TestSettleApprovalDoesNotCountADeny(t *testing.T) {
	ledger := &countingLedger{}
	table := newApprovalTableWithNoMountedLeaf(io.Discard).withLedger(ledger)
	pendingApprovalFor(table, make(chan approvalVerdict, 1), time.Now().Add(time.Hour))
	if !settleApproval(table, pendingApprovalID, approvalAnswer{scope: scopeDeny}) {
		t.Fatal("a deny must be delivered")
	}
	if ledger.grants != 0 {
		t.Fatalf("a deny must not be counted, got %d", ledger.grants)
	}
}

func TestSettleApprovalDoesNotCountAnAnswerThatWasNotDelivered(t *testing.T) {
	cases := map[string]func(*approvalTable){
		"nobody waits for the verdict": func(table *approvalTable) {
			pendingApprovalFor(table, make(chan approvalVerdict), time.Now().Add(time.Hour))
		},
		"the deadline has passed": func(table *approvalTable) {
			pendingApprovalFor(table, make(chan approvalVerdict, 1), time.Now().Add(-time.Hour))
		},
		"the approval is unknown": func(*approvalTable) {},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			ledger := &countingLedger{}
			table := newApprovalTableWithNoMountedLeaf(io.Discard).withLedger(ledger)
			setup(table)
			if settleApproval(table, pendingApprovalID, approvalAnswer{scope: scopeOnce}) {
				t.Fatal("the answer must not be reported as delivered")
			}
			if ledger.grants != 0 {
				t.Fatalf("an undelivered allow must not be counted, got %d", ledger.grants)
			}
		})
	}
}

func TestSettleApprovalWarnsWhenTheGrantCannotBeCounted(t *testing.T) {
	var warnings bytes.Buffer
	ledger := &countingLedger{err: io.ErrShortWrite}
	table := newApprovalTableWithNoMountedLeaf(&warnings).withLedger(ledger).withMessages(clitext.NewMessages(), testLanguage())
	pendingApprovalFor(table, make(chan approvalVerdict, 1), time.Now().Add(time.Hour))
	if !settleApproval(table, pendingApprovalID, approvalAnswer{scope: scopeOnce}) {
		t.Fatal("the answer is delivered even when the count fails")
	}
	if warnings.Len() == 0 {
		t.Fatal("a count that cannot be saved must be reported to the operator")
	}
}

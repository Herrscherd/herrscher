package host

import (
	"context"
	"errors"
	"testing"

	"github.com/Herrscherd/herrscher/core/internal/session/backlog"
)

func TestASeedTheAgentNeverAnsweredReportsWhatStoppedTheAgent(t *testing.T) {
	stopped := errors.New("the backend did not start")
	cases := map[string]struct {
		reply, agent, want error
	}{
		"timeout with a stopped agent":        {backlog.ErrTimeout, stopped, stopped},
		"abandoned with a stopped agent":      {backlog.ErrAbandoned, stopped, stopped},
		"refused budget with a stopped agent": {backlog.ErrRefusedBudget, stopped, backlog.ErrRefusedBudget},
		"timeout alone":                       {backlog.ErrTimeout, nil, backlog.ErrTimeout},
		"abandoned alone":                     {backlog.ErrAbandoned, nil, backlog.ErrAbandoned},
		"timeout with a cancelled agent":      {backlog.ErrTimeout, context.Canceled, backlog.ErrTimeout},
		"abandoned with a cancelled agent":    {backlog.ErrAbandoned, context.Canceled, backlog.ErrAbandoned},
		"an answer":                           {nil, stopped, nil},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			if err := seedReplyError(tc.reply, tc.agent); !errors.Is(err, tc.want) {
				t.Fatalf("error = %v, want %v", err, tc.want)
			}
		})
	}
}

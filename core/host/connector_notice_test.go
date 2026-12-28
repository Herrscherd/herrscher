package host

import (
	"context"
	"fmt"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/connectors"
	"github.com/Herrscherd/herrscher/core/internal/operatorpost"
)

type scriptedLine struct {
	offlineLine

	reached map[string]bool
	posts   *[]string
	posted  bool
}

func (l scriptedLine) Reaches(session string) bool { return l.reached[session] }

func (l scriptedLine) Post(_ context.Context, session string, notice contracts.Notice, _ *operatorpost.Ledger) (connectors.Withdrawal, bool, error) {
	if l.posts != nil {
		*l.posts = append(*l.posts, session+" "+fmt.Sprint(notice.Code))
	}
	return nothingToWithdraw, l.posted, nil
}

func operatorReaching(sessions ...string) scriptedLine {
	return operatorPosting(nil, true, sessions...)
}

func operatorPosting(posts *[]string, posted bool, sessions ...string) scriptedLine {
	reached := make(map[string]bool, len(sessions))
	for _, session := range sessions {
		reached[session] = true
	}
	return scriptedLine{reached: reached, posts: posts, posted: posted}
}

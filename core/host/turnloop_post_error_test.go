package host

import (
	"context"
	"errors"
	"log/slog"
	"testing"

	contracts "github.com/Herrscherd/herrscher-contracts"
)

type idWithErrorPoster struct {
	id  contracts.MessageID
	err error
}

func (p idWithErrorPoster) PostForOperator(context.Context, contracts.Conversation, string) (contracts.MessageID, error) {
	return p.id, p.err
}

func (p idWithErrorPoster) WithdrawForOperator(context.Context, contracts.Conversation, contracts.MessageID) error {
	return nil
}

func TestAnIdentifierReturnedWithAnErrorIsNotAPost(t *testing.T) {
	driver := &sessionDriver{name: "alpha", noticeLog: slog.New(slog.DiscardHandler)}
	conv := contracts.Conversation{Gateway: "fake", ID: "channel"}
	failing := []operatorTarget{{poster: idWithErrorPoster{id: "message-1", err: errors.New("the gateway refused the post")}, conv: conv}}
	if posts := driver.postForOperator(t.Context(), "link", failing); len(posts) != 0 {
		t.Fatalf("postForOperator kept %d posts from a post that failed, want none", len(posts))
	}
	landed := []operatorTarget{{poster: idWithErrorPoster{id: "message-2"}, conv: conv}}
	if posts := driver.postForOperator(t.Context(), "link", landed); len(posts) != 1 {
		t.Fatalf("postForOperator kept %d posts from a post that landed, want one", len(posts))
	}
}

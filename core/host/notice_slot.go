package host

import (
	"context"
	"errors"
	"sync"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/i18n"

	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/operatorpost"
)

type noticeFunc func(session string, notice contracts.Notice)

type operatorChannel struct {
	reaches  func(session string) bool
	post     func(ctx context.Context, session string, notice contracts.Notice, ledger *operatorpost.Ledger) (func(context.Context) bool, bool, error)
	tell     func(ctx context.Context, session string, notice contracts.Notice)
	language func(session string) i18n.Language
}

type noticeSlot struct {
	mu       sync.Mutex
	notify   noticeFunc
	operator operatorChannel
	held     []contracts.Notice
}

func (s *noticeSlot) bind(notify noticeFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.notify = notify
}

func (s *noticeSlot) bindOperator(channel operatorChannel) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.operator = channel
}

func (s *noticeSlot) send(session string, notice contracts.Notice) bool {
	return s.deliver(func() noticeFunc { return s.notify }, session, notice)
}

func (s *noticeSlot) hold(notice contracts.Notice) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.held = append(s.held, notice)
}

func (s *noticeSlot) deliverHeldTo(sessions []string) {
	s.mu.Lock()
	if len(s.held) == 0 || s.notify == nil || len(sessions) == 0 {
		s.mu.Unlock()
		return
	}
	pending := s.held
	s.held = nil
	s.mu.Unlock()
	for _, session := range sessions {
		for _, notice := range pending {
			s.send(session, notice)
		}
	}
}

func (s *noticeSlot) deliverHeld(session string) {
	s.mu.Lock()
	if len(s.held) == 0 || s.notify == nil {
		s.mu.Unlock()
		return
	}
	pending := s.held
	s.held = nil
	s.mu.Unlock()
	for _, notice := range pending {
		s.send(session, notice)
	}
}

func (s *noticeSlot) operatorFor() operatorChannel {
	if s == nil {
		return operatorChannel{}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.operator
}

func (s *noticeSlot) reachesOperator(session string) bool {
	channel := s.operatorFor()
	return channel.reaches != nil && channel.post != nil && channel.reaches(session)
}

func (s *noticeSlot) postToOperator(ctx context.Context, session string, notice contracts.Notice, ledger *operatorpost.Ledger) (func(context.Context) bool, bool, error) {
	channel := s.operatorFor()
	if channel.post == nil {
		return func(context.Context) bool { return true }, false, nil
	}
	withdraw, posted, err := channel.post(ctx, session, notice, ledger)
	if errors.Is(err, operatorpost.ErrLinkUnrecorded) {
		s.send(session, contracts.Notice{Code: contracts.CodeConnectorLinkUnrecorded})
	}
	return withdraw, posted, err
}

func (s *noticeSlot) languageOf(session string) i18n.Language {
	if channel := s.operatorFor(); channel.language != nil {
		return channel.language(session)
	}
	return i18n.English
}

func (s *noticeSlot) tellOperator(ctx context.Context, session string, notice contracts.Notice) {
	if channel := s.operatorFor(); channel.tell != nil {
		channel.tell(ctx, session, notice)
	}
}

func (s *noticeSlot) deliver(pick func() noticeFunc, session string, notice contracts.Notice) bool {
	if s == nil {
		return false
	}
	s.mu.Lock()
	notify := pick()
	s.mu.Unlock()
	if notify == nil {
		return false
	}
	notify(session, notice)
	return true
}

func (s *noticeSlot) askOperator(session, key, reason string) error {
	asked := contracts.Notice{Code: contracts.CodeDaemonEnvRequested, Args: []contracts.Arg{contracts.Text(clitext.ParamKey, key), contracts.Text(clitext.ParamReason, reason)}}
	if !s.send(session, asked) {
		return errEnvRequestUnheard
	}
	return nil
}

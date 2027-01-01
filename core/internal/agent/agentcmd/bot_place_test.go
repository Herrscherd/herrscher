package agentcmd_test

import (
	"context"
	"strings"
	"sync"
	"testing"

	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

const (
	hallPlace     = "hall"
	hallID        = "101"
	yardPlace     = "yard"
	yardID        = "202"
	oldChannelID  = "5"
	placedChannel = runningGateway + ":" + hallID
)

type refreshSeesStore struct {
	*fakeDesk
	store *agent.Store
	seen  []string
}

func (r *refreshSeesStore) RefreshBot(context.Context, string) error {
	channels, err := r.store.Channels(rin)
	if err != nil {
		return err
	}
	for index := range channels {
		r.seen = append(r.seen, channels[index].String())
	}
	return nil
}

func placeWith(t *testing.T, opened *desk, place string) string {
	t.Helper()
	return opened.must(t, "bot", "place", "--name", rin, "--gateway", runningGateway, "--place", place)
}

func placesOpened(t *testing.T) *desk {
	t.Helper()
	opened := deskWithRin(t, runningGateway)
	opened.platform = &fakeDesk{placeIDs: map[string]string{hallPlace: hallID, yardPlace: yardID}}
	return opened
}

func TestBotPlaceAddsTheConversationAndTheAgentAnswersThere(t *testing.T) {
	opened := placesOpened(t)
	placeWith(t, opened, hallPlace)
	shown := opened.shown(t, rin)
	if shown.Reply != "channels" || len(shown.Channels) != 1 || shown.Channels[0] != placedChannel {
		t.Fatalf("reply = %q, channels = %v, want channels and [%s]", shown.Reply, shown.Channels, placedChannel)
	}
}

func TestBotPlaceAddsTheConversationAfterTheOnesKept(t *testing.T) {
	opened := placesOpened(t)
	opened.must(t, "agent", "set-reply", "--name", rin, "mention", runningGateway+":"+oldChannelID)
	text := placeWith(t, opened, hallPlace)
	shown := opened.shown(t, rin)
	want := []string{runningGateway + ":" + oldChannelID, placedChannel}
	if len(shown.Channels) != 2 || shown.Channels[0] != want[0] || shown.Channels[1] != want[1] {
		t.Fatalf("channels = %v, want %v", shown.Channels, want)
	}
	if !strings.Contains(text, want[0]) || !strings.Contains(text, want[1]) {
		t.Fatalf("answer %q must name every conversation the agent answers in", text)
	}
}

func TestBotPlaceAnswersAConversationAlreadyListedWithoutDuplicatingIt(t *testing.T) {
	opened := placesOpened(t)
	placeWith(t, opened, hallPlace)
	text := placeWith(t, opened, hallPlace)
	if !strings.Contains(text, "already") {
		t.Fatalf("answer %q must say the conversation is already listed", text)
	}
	if shown := opened.shown(t, rin); len(shown.Channels) != 1 {
		t.Fatalf("channels = %v, want the conversation once", shown.Channels)
	}
}

func TestBotPlaceRefusesAnAgentThatNeverAnswersWithoutWriting(t *testing.T) {
	opened := placesOpened(t)
	opened.must(t, "agent", "set-reply", "--name", rin, "never")
	requireKey(t, opened.refused(t, "bot", "place", "--name", rin, "--gateway", runningGateway, "--place", hallPlace), clitext.HostErrBotPlaceNever)
	shown := opened.shown(t, rin)
	if shown.Reply != "never" || len(shown.Channels) != 0 {
		t.Fatalf("reply = %q, channels = %v, want never and none", shown.Reply, shown.Channels)
	}
}

func TestBotPlaceRefusesWithoutWritingWhenTheBotCannotPlaceTheConversation(t *testing.T) {
	refusals := map[string]struct {
		err  error
		want clitext.Key
	}{
		"no own bot": {gateway.ErrNoOwnBot, clitext.HostErrBotNoOwnBot},
		"unknown":    {gateway.ErrUnknownBotPlace, clitext.HostErrBotPlaceUnknown},
		"ambiguous":  {gateway.ErrAmbiguousBotPlace, clitext.HostErrBotPlaceAmbiguous},
		"platform":   {errPlatformDown, clitext.HostErrBotPlaceUnreachable},
	}
	for name, tc := range refusals {
		t.Run(name, func(t *testing.T) {
			opened := deskWithRin(t, runningGateway)
			opened.platform = &fakeDesk{placeErr: tc.err}
			requireKey(t, opened.refused(t, "bot", "place", "--name", rin, "--gateway", runningGateway, "--place", hallPlace), tc.want)
			if shown := opened.shown(t, rin); len(shown.Channels) != 0 || shown.Reply != "mention" {
				t.Fatalf("reply = %q, channels = %v, want nothing written", shown.Reply, shown.Channels)
			}
		})
	}
}

func TestBotPlaceSaysThePlatformDidNotAnswerNotThatThePlaceIsMissing(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	opened.platform = &fakeDesk{placeErr: errPlatformDown}
	err := opened.refused(t, "bot", "place", "--name", rin, "--gateway", runningGateway, "--place", hallPlace)
	if strings.Contains(err.Error(), "no such") {
		t.Fatalf("err = %v, a platform outage must not read as a missing conversation", err)
	}
}

func TestBotPlaceRefusesAGatewayWithoutBotDesk(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	requireKey(t, opened.refused(t, "bot", "place", "--name", rin, "--gateway", runningGateway, "--place", hallPlace), clitext.HostErrBotPlaceNoDesk)
}

func TestBotPlaceRefusesAnUnknownGatewayAndAnUnknownAgent(t *testing.T) {
	opened := placesOpened(t)
	requireKey(t, opened.refused(t, "bot", "place", "--name", rin, "--gateway", stoppedGateway, "--place", hallPlace), clitext.HostErrBotGateway)
	opened.refused(t, "bot", "place", "--name", "nobody", "--gateway", runningGateway, "--place", hallPlace)
	if shown := opened.shown(t, rin); len(shown.Channels) != 0 {
		t.Fatalf("channels = %v, want nothing written", shown.Channels)
	}
}

func TestBotPlaceRefusesAnEmptyConversation(t *testing.T) {
	opened := placesOpened(t)
	requireKey(t, opened.refused(t, "bot", "place", "--name", rin, "--gateway", runningGateway, "--place", "  "), clitext.HostErrBotPlaceMissing)
}

func TestBotPlaceRefreshesTheBotOnceTheConversationIsWritten(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	watcher := &refreshSeesStore{fakeDesk: &fakeDesk{placeIDs: map[string]string{hallPlace: hallID}}, store: opened.store}
	opened.platform = watcher
	placeWith(t, opened, hallPlace)
	if len(watcher.seen) != 1 || watcher.seen[0] != placedChannel {
		t.Fatalf("refresh saw %v, want the conversation already written", watcher.seen)
	}
}

func TestBotPlaceKeepsTheConversationWhenTheRefreshFails(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	opened.platform = &fakeDesk{placeIDs: map[string]string{hallPlace: hallID}, refreshErr: errPlatformDown}
	text := placeWith(t, opened, hallPlace)
	if !strings.Contains(text, "not updated") {
		t.Fatalf("answer %q must say the presence was not applied", text)
	}
	if shown := opened.shown(t, rin); len(shown.Channels) != 1 {
		t.Fatalf("channels = %v, want the conversation kept", shown.Channels)
	}
}

func TestBotPlaceKeepsBothConversationsWhenTwoArriveAtOnce(t *testing.T) {
	opened := placesOpened(t)
	var group sync.WaitGroup
	errs := make([]error, 2)
	for index, place := range []string{hallPlace, yardPlace} {
		group.Add(1)
		go func() {
			defer group.Done()
			_, errs[index] = opened.run(t, "bot", "place", "--name", rin, "--gateway", runningGateway, "--place", place)
		}()
	}
	group.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if shown := opened.shown(t, rin); len(shown.Channels) != 2 {
		t.Fatalf("channels = %v, want both conversations", shown.Channels)
	}
}

func TestBotShowReadsThePlaceBackInItsPlaces(t *testing.T) {
	opened := placesOpened(t)
	placeWith(t, opened, hallPlace)
	channels, err := opened.store.Channels(rin)
	if err != nil {
		t.Fatal(err)
	}
	standing := fullStanding()
	standing.Places = nil
	for index := range channels {
		standing.Places = append(standing.Places, gateway.BotPlace{Name: channels[index].Conversation, Trigger: "channels", Answers: true})
	}
	opened.platform = &fakeDesk{standing: standing}
	shown := showJSON(t, opened, "bot", "show", "--name", rin, "--gateway", runningGateway, "--json")
	places, listed := shown["places"].([]any)
	if !listed || len(places) != 1 {
		t.Fatalf("places = %v, want the placed conversation", shown["places"])
	}
	place, isObject := places[0].(map[string]any)
	if !isObject || place["name"] != hallID {
		t.Fatalf("places = %v, want %s", places, hallID)
	}
}

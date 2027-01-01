package host

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher-contracts/command"
	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher-contracts/plugin"
	"github.com/Herrscherd/herrscher/core/internal/noticeroute"
	"github.com/Herrscherd/herrscher/core/internal/settings"
)

const (
	chatKind     = "chat"
	chatKey      = "allowed_chats"
	chatEnv      = "CHAT_ALLOWED_CHATS"
	refusedChat  = "-999"
	admittedChat = "-100"
)

type chatGateway struct {
	placeGateway

	chats    []gateway.AdmittedChat
	listErr  error
	blocks   bool
	untitled bool
	admitted []string
}

func newChatGateway() *chatGateway {
	return &chatGateway{placeGateway: placeGateway{kind: chatKind}}
}

func (g *chatGateway) AdmittedChats(ctx context.Context) ([]gateway.AdmittedChat, error) {
	if g.blocks {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if g.untitled {
		<-ctx.Done()
	}
	return g.chats, g.listErr
}

func (g *chatGateway) AdmitChat(_ context.Context, chat string, keep gateway.KeepSetting) error {
	if chat == refusedChat {
		return fmt.Errorf("%w: %q", gateway.ErrChatRefused, chat)
	}
	if err := keep(chatKey, chat); err != nil {
		return err
	}
	g.admitted = append(g.admitted, chat)
	return nil
}

type chatHome struct {
	envFile string
	vault   string
}

func (h chatHome) variables() *settings.Variables {
	return settings.NewVariables(settings.Places{File: func() string { return h.envFile }, Vault: func() string { return h.vault }})
}

func chatFamily(t *testing.T, gate *chatGateway, config []contracts.Setting) (gatewayFamily, chatHome) {
	t.Helper()
	family := gatewayFamilyFor(t, nil)
	family.sessions.gateways = []Deps{{Gateway: gate}}
	home := chatHome{envFile: filepath.Join(t.TempDir(), "herrscher.env"), vault: t.TempDir()}
	installed := []plugin.Plugin{{Manifest: contracts.Manifest{Kind: chatKind, Config: config}}}
	family.plugins = settings.NewPlugins(func() []plugin.Plugin { return installed }, home.variables())
	return family, home
}

func allowedConfig() []contracts.Setting {
	return []contracts.Setting{{Key: chatKey, Env: chatEnv}}
}

func allowInput(gatewayName, chat string) command.Input {
	return command.Input{Args: map[string]string{paramAllowGateway: gatewayName, paramAllowChat: chat}}
}

func TestAllowAdmitsTheChatAndKeepsItAcrossARestart(t *testing.T) {
	gate := newChatGateway()
	family, home := chatFamily(t, gate, allowedConfig())
	if _, err := family.allowRun(operatorContext(), allowInput(chatKind, admittedChat)); err != nil {
		t.Fatal(err)
	}
	if len(gate.admitted) != 1 || gate.admitted[0] != admittedChat {
		t.Fatalf("admitted = %v, want the chat once", gate.admitted)
	}
	restarted, err := home.variables().Named(t.Context(), chatEnv)
	if err != nil {
		t.Fatal(err)
	}
	if len(restarted) != 1 || !restarted[0].Hidden {
		t.Fatalf("after a restart the vault holds %v, want the admitted chat as a secret", restarted)
	}
}

func TestAllowRefusesAChatTheGatewayCannotListenToAndWritesNothing(t *testing.T) {
	gate := newChatGateway()
	family, home := chatFamily(t, gate, allowedConfig())
	_, err := family.allowRun(operatorContext(), allowInput(chatKind, refusedChat))
	if err == nil {
		t.Fatal("a chat the gateway cannot listen to was admitted")
	}
	if want := "cannot listen to chat " + refusedChat; !strings.Contains(err.Error(), want) {
		t.Fatalf("refusal %q does not say %q", err, want)
	}
	if len(gate.admitted) != 0 {
		t.Fatalf("admitted = %v after a refusal, want none", gate.admitted)
	}
	if _, statErr := os.Stat(home.envFile); !errors.Is(statErr, os.ErrNotExist) {
		t.Fatalf("the settings file was written after a refusal: %v", statErr)
	}
}

func TestAllowRefusesAGatewayThatAdmitsNoChatsOneByOne(t *testing.T) {
	family := placedFamily(t, chatKind)
	if _, err := family.allowRun(operatorContext(), allowInput(chatKind, admittedChat)); err == nil {
		t.Fatal("a gateway without a chat port admitted a chat")
	}
}

func TestAllowRefusesAnUnpluggedGateway(t *testing.T) {
	gate := newChatGateway()
	family, _ := chatFamily(t, gate, allowedConfig())
	if _, err := family.allowRun(operatorContext(), allowInput("ghost", admittedChat)); err == nil {
		t.Fatal("an unplugged gateway admitted a chat")
	}
	if len(gate.admitted) != 0 {
		t.Fatalf("admitted = %v for an unplugged gateway, want none", gate.admitted)
	}
}

func TestAChatIsNotAdmittedWhenItsSettingCannotBeKept(t *testing.T) {
	gate := newChatGateway()
	family, _ := chatFamily(t, gate, []contracts.Setting{{Key: chatKey}})
	_, err := family.allowRun(operatorContext(), allowInput(chatKind, admittedChat))
	if !errors.Is(err, settings.ErrNoVariable) {
		t.Fatalf("error = %v, want the missing variable", err)
	}
	if len(gate.admitted) != 0 {
		t.Fatalf("admitted = %v although the setting was not kept, want none", gate.admitted)
	}
}

func TestTheListShowsTheChatsAnOperatorCanRead(t *testing.T) {
	gate := newChatGateway()
	gate.chats = []gateway.AdmittedChat{{ID: admittedChat, Title: "Ops", Shared: true}, {ID: "42"}}
	family, _ := chatFamily(t, gate, allowedConfig())
	data, err := json.Marshal(listingOf(operatorContext(), t, family))
	must(t, err)
	want := `"chats":[{"id":"-100","title":"Ops","shared":true},{"id":"42","shared":false}]`
	if !strings.Contains(string(data), want) {
		t.Fatalf("list JSON %s lacks %s", data, want)
	}
}

func TestTheListLeavesChatsOutForAViewer(t *testing.T) {
	gate := newChatGateway()
	gate.chats = []gateway.AdmittedChat{{ID: admittedChat, Title: "Ops"}}
	family, _ := chatFamily(t, gate, allowedConfig())
	data, err := json.Marshal(listingOf(outsiderContext(), t, family))
	must(t, err)
	if strings.Contains(string(data), `"chats"`) {
		t.Fatalf("list JSON %s shows chats to a viewer", data)
	}
}

func TestAnEmptyChatListIsAnEmptyArray(t *testing.T) {
	family, _ := chatFamily(t, newChatGateway(), allowedConfig())
	data, err := json.Marshal(listingOf(operatorContext(), t, family))
	must(t, err)
	if !strings.Contains(string(data), `"chats":[]`) {
		t.Fatalf("list JSON %s lacks an empty chats array", data)
	}
}

func TestAnUnreadableChatListLeavesChatsOutAndKeepsTheList(t *testing.T) {
	gate := newChatGateway()
	gate.listErr = errors.New("platform down")
	family, _ := chatFamily(t, gate, allowedConfig())
	if row := rowNamed(t, listingOf(operatorContext(), t, family)); row.Chats != nil {
		t.Fatalf("chats = %+v, want none when the read fails", row.Chats)
	}
}

func TestASlowChatListLeavesChatsOutAtItsDeadline(t *testing.T) {
	gate := newChatGateway()
	gate.blocks = true
	family, _ := chatFamily(t, gate, allowedConfig())
	family.chatWait = time.Millisecond
	if row := rowNamed(t, listingOf(operatorContext(), t, family)); row.Chats != nil {
		t.Fatalf("chats = %+v, want none past the deadline", row.Chats)
	}
}

func TestChatsWhoseTitlesCameTooLateStayListed(t *testing.T) {
	gate := newChatGateway()
	gate.untitled = true
	gate.chats = []gateway.AdmittedChat{{ID: admittedChat, Shared: true}}
	family, _ := chatFamily(t, gate, allowedConfig())
	family.chatWait = time.Millisecond
	row := rowNamed(t, listingOf(operatorContext(), t, family))
	if row.Chats == nil || len(*row.Chats) != 1 || (*row.Chats)[0].ID != admittedChat {
		t.Fatalf("chats = %+v, want the chat kept without its title", row.Chats)
	}
}

func TestAGatewayWithoutChatPortHasNoChatsField(t *testing.T) {
	family := placedFamily(t, chatKind)
	data, err := json.Marshal(listingOf(operatorContext(), t, family))
	must(t, err)
	if strings.Contains(string(data), `"chats"`) {
		t.Fatalf("list JSON %s shows chats for a gateway without a chat port", data)
	}
}

func TestTheListShowsWhatEachGatewayReceives(t *testing.T) {
	family := placedFamily(t, chatKind)
	if got := rowNamed(t, listingOf(operatorContext(), t, family)).Receives; strings.Join(deliveryNames(got), ",") != "messages,approvals,turns,ci" {
		t.Fatalf("receives = %v, want every delivery", got)
	}
	must(t, family.store.ChangeGatewayEnabled(chatKind, false))
	data, err := json.Marshal(listingOf(operatorContext(), t, family))
	must(t, err)
	if !strings.Contains(string(data), `"receives":[]`) {
		t.Fatalf("list JSON %s does not show a switched-off gateway receiving nothing", data)
	}
}

func deliveryNames(deliveries []noticeroute.Delivery) []string {
	names := make([]string, 0, len(deliveries))
	for _, delivery := range deliveries {
		names = append(names, string(delivery))
	}
	return names
}

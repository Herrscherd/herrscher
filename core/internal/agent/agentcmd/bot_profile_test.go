package agentcmd_test

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/Herrscherd/herrscher-contracts/gateway"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

const (
	profileAbout    = "a patient helper"
	botFileMarker   = "bot"
	ruleStampedYear = 2000
)

func ruleStamp() time.Time {
	return time.Date(ruleStampedYear, time.January, 1, 0, 0, 0, 0, time.UTC)
}

func stampRules(t *testing.T, opened *desk) {
	t.Helper()
	stamp := ruleStamp()
	walkRules(t, opened, func(path string) {
		if err := os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
	})
}

func rewrittenRules(t *testing.T, opened *desk) []string {
	t.Helper()
	var rewritten []string
	walkRules(t, opened, func(path string) {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if !info.ModTime().Equal(ruleStamp()) {
			rewritten = append(rewritten, filepath.Base(path))
		}
	})
	return rewritten
}

func walkRules(t *testing.T, opened *desk, visit func(path string)) {
	t.Helper()
	err := filepath.WalkDir(opened.root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if !entry.IsDir() && strings.Contains(entry.Name(), botFileMarker) {
			visit(path)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func setAgentImage(t *testing.T, opened *desk, width, height int) {
	t.Helper()
	opened.set(t, "avatar", storePicture(t, opened, width, height))
}

func platformOf(t *testing.T, opened *desk) *fakeDesk {
	t.Helper()
	platform := &fakeDesk{}
	opened.platform = platform
	return platform
}

func showsInheritedImage(t *testing.T, opened *desk) bool {
	t.Helper()
	shown := showJSON(t, opened, "bot", "show", "--name", rin, "--gateway", runningGateway, "--json")
	return childOf(t, shown, "profile")["inheritsImage"] == true
}

func TestBotSetAboutAloneWritesOnlyTheProfile(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	platform := platformOf(t, opened)
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--active", "on")
	platform.writes = nil
	stampRules(t, opened)
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--about", profileAbout)
	if len(platform.writes) != 1 || platform.writes[0].About == nil || *platform.writes[0].About != profileAbout {
		t.Fatalf("writes = %+v, want one write of the about text", platform.writes)
	}
	if platform.writes[0].Nickname != nil || platform.writes[0].Image != nil || platform.writes[0].Banner != nil {
		t.Fatalf("writes = %+v, want only the about text", platform.writes[0])
	}
	if rewritten := rewrittenRules(t, opened); len(rewritten) != 0 {
		t.Fatalf("rule files rewritten by an about-only set: %v", rewritten)
	}
}

func TestBotSetActiveAloneNeverCallsThePlatform(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	platform := platformOf(t, opened)
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--active", "off")
	if len(platform.writes) != 0 {
		t.Fatalf("writes = %+v, want none for an active-only set", platform.writes)
	}
}

func TestBotSetRefusedValueWritesNothingOnThePlatform(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	platform := platformOf(t, opened)
	requireKey(t, opened.refused(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--about", profileAbout, "--daily", "abc"), clitext.HostErrBotAmount)
	if len(platform.writes) != 0 {
		t.Fatalf("writes = %+v, want none when a value is refused", platform.writes)
	}
}

func TestBotSetUnknownGatewayIsRefusedBeforeThePlatform(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	platform := platformOf(t, opened)
	requireKey(t, opened.refused(t, "bot", "set", "--name", rin, "--gateway", stoppedGateway, "--about", profileAbout), clitext.HostErrBotGateway)
	if len(platform.writes) != 0 {
		t.Fatalf("writes = %+v, want none for an unknown gateway", platform.writes)
	}
}

func TestBotSetUnknownAgentIsRefusedBeforeThePlatform(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	platform := platformOf(t, opened)
	err := opened.refused(t, "bot", "set", "--name", "nobody", "--gateway", runningGateway, "--about", profileAbout)
	if _, missing := errors.AsType[*agent.NotFoundError](err); !missing {
		t.Fatalf("refusal = %v, want the unknown agent", err)
	}
	if len(platform.writes) != 0 {
		t.Fatalf("writes = %+v, want none for an unknown agent", platform.writes)
	}
}

func TestBotSetEmptyNicknameClearsIt(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	platform := platformOf(t, opened)
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--nickname", "")
	if len(platform.writes) != 1 || platform.writes[0].Nickname == nil || *platform.writes[0].Nickname != "" {
		t.Fatalf("writes = %+v, want the nickname cleared", platform.writes)
	}
	if platform.writes[0].About != nil {
		t.Fatalf("about = %v, want it left as it is", *platform.writes[0].About)
	}
}

func TestBotSetBannerFromFileSendsItsPicture(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	platform := platformOf(t, opened)
	path := writePictureFile(t, "banner.png", pictureBytes(t, 9, 4))
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--banner", path)
	banner := platform.writes[0].Banner
	if banner == nil || len(banner.Data) == 0 || banner.Format != "png" || banner.Width != 9 || banner.Height != 4 {
		t.Fatalf("banner = %+v, want the 9x4 png file", banner)
	}
}

func TestBotSetEmptyBannerRemovesTheBanner(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	platform := platformOf(t, opened)
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--banner", "")
	banner := platform.writes[0].Banner
	if banner == nil || len(banner.Data) != 0 {
		t.Fatalf("banner = %+v, want an empty picture that clears it", banner)
	}
}

func TestBotSetBannerRefusesAFileThatIsNotAPicture(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	platform := platformOf(t, opened)
	path := writePictureFile(t, "notes.txt", []byte("not a picture"))
	requireKey(t, opened.refused(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--banner", path), clitext.HostErrAvatarFormat)
	if len(platform.writes) != 0 {
		t.Fatalf("writes = %+v, want none for a banner that is not a picture", platform.writes)
	}
}

func TestBotSetInheritImageOnSendsTheAgentPictureAndStoresTheRule(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	platform := platformOf(t, opened)
	setAgentImage(t, opened, 8, 6)
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--inherit-image", "on")
	image := platform.writes[0].Image
	if image == nil || image.Format != "png" || image.Width != 8 || image.Height != 6 {
		t.Fatalf("image = %+v, want the 8x6 agent picture", image)
	}
	if !showsInheritedImage(t, opened) {
		t.Fatal("inheritsImage = false after inherit-image on")
	}
}

func TestBotSetInheritImageOnWithoutPictureRefusesAndStoresNothing(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	platform := platformOf(t, opened)
	requireKey(t, opened.refused(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--inherit-image", "on"), clitext.HostErrBotNoImage)
	if len(platform.writes) != 0 || showsInheritedImage(t, opened) {
		t.Fatalf("writes = %+v, inherits = %v, want nothing stored", platform.writes, showsInheritedImage(t, opened))
	}
}

func TestBotSetInheritImageOffTouchesNoPlatform(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	platform := platformOf(t, opened)
	setAgentImage(t, opened, 8, 6)
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--inherit-image", "on")
	platform.writes = nil
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--inherit-image", "off")
	if len(platform.writes) != 0 || showsInheritedImage(t, opened) {
		t.Fatalf("writes = %+v, want none when the image is no longer inherited", platform.writes)
	}
}

func TestBotSetPlatformRefusalKeepsTheRuleUnchanged(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	platform := platformOf(t, opened)
	setAgentImage(t, opened, 8, 6)
	platform.writeErr = gateway.ErrBotProfileRefused
	requireKey(t, opened.refused(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--inherit-image", "on"), clitext.HostErrBotRefused)
	if showsInheritedImage(t, opened) {
		t.Fatal("inheritsImage = true after the platform refused the picture")
	}
}

func TestBotSetPlatformTimeoutIsAnErrorNotASuccess(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	platform := platformOf(t, opened)
	platform.blockWrite = true
	requireKey(t, opened.refused(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--about", profileAbout), clitext.HostErrBotPlatform)
}

func TestBotSetWithoutOwnBotSaysSo(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	platform := platformOf(t, opened)
	platform.writeErr = gateway.ErrNoOwnBot
	requireKey(t, opened.refused(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--about", profileAbout), clitext.HostErrBotNoOwnBot)
}

func TestBotSetWithoutDeskSaysSo(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	requireKey(t, opened.refused(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--about", profileAbout), clitext.HostErrBotNoDesk)
}

func TestAvatarChangeRewritesTheBotImageWhenInherited(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	platform := platformOf(t, opened)
	setAgentImage(t, opened, 8, 6)
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--inherit-image", "on")
	setAgentImage(t, opened, 5, 5)
	if len(platform.writes) != 2 || platform.writes[1].Image == nil || platform.writes[1].Image.Width != 5 {
		t.Fatalf("writes = %+v, want the new agent picture written to the bot", platform.writes)
	}
}

func TestAvatarChangeLeavesTheBotImageAloneWhenNotInherited(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	platform := platformOf(t, opened)
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--about", profileAbout)
	setAgentImage(t, opened, 5, 5)
	for _, write := range platform.writes {
		if write.Image != nil {
			t.Fatalf("writes = %+v, want no image written without inherit-image", platform.writes)
		}
	}
}

func TestAvatarChangeNamesTheGatewayThatDidNotFollow(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	platform := platformOf(t, opened)
	setAgentImage(t, opened, 8, 6)
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--inherit-image", "on")
	platform.writeErr = gateway.ErrBotProfileRefused
	value := storePicture(t, opened, 5, 5)
	text := opened.must(t, "agent", "set-avatar", "--name", rin, "--value", value)
	if !strings.Contains(text, runningGateway) {
		t.Fatalf("reply = %q, want it to name %s", text, runningGateway)
	}
	if opened.shown(t, rin).Avatar != value {
		t.Fatal("the agent picture did not change although the bot refused to follow")
	}
}

func TestAvatarFrameRewritesTheFramedBotImage(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	platform := platformOf(t, opened)
	setAgentImage(t, opened, 8, 6)
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--inherit-image", "on")
	opened.must(t, "agent", "avatar", "frame", "--name", rin, "--zoom", "100", "--turn", "0", "--x", "0", "--y", "0")
	if len(platform.writes) != 2 || platform.writes[1].Image == nil || platform.writes[1].Image.Format != "png" {
		t.Fatalf("writes = %+v, want the framed picture written to the bot", platform.writes)
	}
}

func showsInheritedName(t *testing.T, opened *desk) bool {
	t.Helper()
	shown := showJSON(t, opened, "bot", "show", "--name", rin, "--gateway", runningGateway, "--json")
	return childOf(t, shown, "profile")["inheritsName"] == true
}

func TestBotSetInheritNameOnWritesTheAgentNameAsNickname(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	platform := platformOf(t, opened)
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--inherit-name", "on")
	if len(platform.writes) != 1 || platform.writes[0].Nickname == nil || *platform.writes[0].Nickname != rin {
		t.Fatalf("writes = %+v, want the agent name written as nickname", platform.writes)
	}
	if !showsInheritedName(t, opened) {
		t.Fatal("inheritsName = false after inherit-name on")
	}
}

func TestBotSetInheritNameOnRefusedByThePlatformStoresNothing(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	platform := platformOf(t, opened)
	platform.writeErr = gateway.ErrBotProfileRefused
	requireKey(t, opened.refused(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--inherit-name", "on"), clitext.HostErrBotRefused)
	if showsInheritedName(t, opened) {
		t.Fatal("inheritsName = true after the platform refused the nickname")
	}
}

func TestBotSetInheritNameOnWithoutOwnBotStoresNothing(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	platform := platformOf(t, opened)
	platform.writeErr = gateway.ErrNoOwnBot
	requireKey(t, opened.refused(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--inherit-name", "on"), clitext.HostErrBotNoOwnBot)
	if showsInheritedName(t, opened) {
		t.Fatal("inheritsName = true without a bot of its own")
	}
}

func TestBotSetInheritNameOffTouchesNoPlatform(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	platform := platformOf(t, opened)
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--inherit-name", "on")
	platform.writes = nil
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--inherit-name", "off")
	if len(platform.writes) != 0 || showsInheritedName(t, opened) {
		t.Fatalf("writes = %+v, inherits = %v, want none when the name is no longer inherited", platform.writes, showsInheritedName(t, opened))
	}
}

func TestBotSetInheritNameWithNicknameIsRefused(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	platform := platformOf(t, opened)
	requireKey(t, opened.refused(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--inherit-name", "on", "--nickname", "other"), clitext.HostErrBotNameNickname)
	if len(platform.writes) != 0 || showsInheritedName(t, opened) {
		t.Fatalf("writes = %+v, want nothing stored or written", platform.writes)
	}
}

func TestBotSetNicknameAloneTurnsTheInheritedNameOff(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	platform := platformOf(t, opened)
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--inherit-name", "on")
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--nickname", "other")
	if len(platform.writes) != 2 || platform.writes[1].Nickname == nil || *platform.writes[1].Nickname != "other" {
		t.Fatalf("writes = %+v, want the nickname of its own written", platform.writes)
	}
	if showsInheritedName(t, opened) {
		t.Fatal("inheritsName = true after a nickname of its own")
	}
}

func TestBotSetInheritImageAndNameShareOneCall(t *testing.T) {
	opened := deskWithRin(t, runningGateway)
	platform := platformOf(t, opened)
	setAgentImage(t, opened, 8, 6)
	opened.must(t, "bot", "set", "--name", rin, "--gateway", runningGateway, "--inherit-image", "on", "--inherit-name", "on")
	writes := platform.writes
	if len(writes) != 1 || writes[0].Image == nil || writes[0].Nickname == nil || *writes[0].Nickname != rin {
		t.Fatalf("writes = %+v, want one write with the picture and the name", writes)
	}
	if !showsInheritedImage(t, opened) || !showsInheritedName(t, opened) {
		t.Fatal("the picture and the name are not both inherited")
	}
}

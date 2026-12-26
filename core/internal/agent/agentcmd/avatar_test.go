package agentcmd_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	contracts "github.com/Herrscherd/herrscher-contracts"
	"github.com/Herrscherd/herrscher/core/clitext"
	"github.com/Herrscherd/herrscher/core/internal/agent"
)

const (
	pictureFileMode = 0o600
	bankAddress     = "family-1:bank-1:abc123"
)

type storedPicture struct {
	Value string `json:"value"`
}

type pictureContent struct {
	Format string `json:"format"`
	Data   string `json:"data"`
}

type versionRow struct {
	Value     string    `json:"value"`
	CreatedAt time.Time `json:"createdAt"`
}

func pictureBytes(t *testing.T, width, height int) []byte {
	t.Helper()
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			canvas.Set(x, y, color.RGBA{R: uint8(width), G: uint8(x), B: uint8(y), A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, canvas); err != nil {
		t.Fatalf("encode picture: %v", err)
	}
	return buf.Bytes()
}

func writePictureFile(t *testing.T, name string, content []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, content, pictureFileMode); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return path
}

func storePicture(t *testing.T, d *desk, width, height int) string {
	t.Helper()
	path := writePictureFile(t, "picture.png", pictureBytes(t, width, height))
	return decoded[storedPicture](t, d.must(t, "agent", "avatar", "store", "--name", rin, "--file", path, "--json")).Value
}

func TestAvatarStoreReturnsTheValueOfAPicture(t *testing.T) {
	d := deskWithRin(t)
	got := decoded[storedPicture](t, d.must(t, "agent", "avatar", "store", "--name", rin, "--file", writePictureFile(t, "rin.png", pictureBytes(t, 4, 4)), "--json"))
	if !strings.HasSuffix(got.Value, ".png") {
		t.Fatalf("value = %q, want a png name", got.Value)
	}
}

func TestAvatarStoreRefusesAFileThatIsNotAPicture(t *testing.T) {
	d := deskWithRin(t)
	path := writePictureFile(t, "notes.txt", []byte("not a picture"))
	requireKey(t, d.refused(t, "agent", "avatar", "store", "--name", rin, "--file", path), clitext.HostErrAvatarFormat)
}

func TestAvatarVersionsListNewestFirst(t *testing.T) {
	d := deskWithRin(t)
	older := storePicture(t, d, 2, 2)
	newer := storePicture(t, d, 3, 3)
	rows := decoded[[]versionRow](t, d.must(t, "agent", "avatar", "versions", "--name", rin, "--json"))
	values := make([]string, 0, len(rows))
	for index := range rows {
		values = append(values, rows[index].Value)
	}
	if !slices.Equal(values, []string{newer, older}) {
		t.Fatalf("versions = %v, want %v", values, []string{newer, older})
	}
}

func TestAvatarFrameIsShownAndRefusesAnOffsetOutsideTheZoom(t *testing.T) {
	d := deskWithRin(t)
	value := storePicture(t, d, 8, 8)
	d.must(t, "agent", "set-avatar", "--name", rin, "--value", value)
	requireKey(t, d.refused(t, "agent", "avatar", "frame", "--name", rin, "--zoom", "100", "--turn", "0", "--x", "60", "--y", "0"), clitext.HostErrAgentValue)
	d.must(t, "agent", "avatar", "frame", "--name", rin, "--zoom", "120", "--turn", "90", "--x", "5", "--y", "-5")
	shown := decoded[map[string]any](t, d.must(t, "agent", "show", "--name", rin, "--json"))
	if _, found := shown["avatarFrame"]; !found {
		t.Fatalf("show = %v, want an avatarFrame", shown)
	}
}

func TestAvatarContentReadsABankAddressThroughTheConnector(t *testing.T) {
	d := deskWithRin(t)
	picture := pictureBytes(t, 5, 5)
	var asked []string
	d.plugin = func(_ context.Context, args []string) (contracts.Result, error) {
		asked = args
		return contracts.DataResult(map[string]any{"format": "png", "data": base64.StdEncoding.EncodeToString(picture)}), nil
	}
	got := decoded[pictureContent](t, d.must(t, "agent", "avatar", "content", "--value", bankAddress, "--json"))
	if want := []string{"family-1", "content", "--bank", "bank-1", "--hash", "abc123"}; !slices.Equal(asked, want) {
		t.Fatalf("connector called with %v, want %v", asked, want)
	}
	if got.Format != "png" || got.Data != base64.StdEncoding.EncodeToString(picture) {
		t.Fatalf("content = %q %q, want the connector picture", got.Format, got.Data)
	}
}

func TestAvatarContentRefusesABankPictureOverTheSideLimit(t *testing.T) {
	d := deskWithRin(t)
	d.plugin = func(context.Context, []string) (contracts.Result, error) {
		return contracts.DataResult(map[string]any{"data": base64.StdEncoding.EncodeToString(pictureBytes(t, agent.MaxAvatarSide+1, 1))}), nil
	}
	requireKey(t, d.refused(t, "agent", "avatar", "content", "--value", bankAddress), clitext.HostErrAvatarSide)
}

func TestAvatarContentRefusesABankAnswerThatIsNotAPicture(t *testing.T) {
	d := deskWithRin(t)
	d.plugin = func(context.Context, []string) (contracts.Result, error) {
		return contracts.DataResult(map[string]any{"data": base64.StdEncoding.EncodeToString([]byte("not a picture"))}), nil
	}
	requireKey(t, d.refused(t, "agent", "avatar", "content", "--value", bankAddress), clitext.HostErrAvatarFormat)
}

func TestAvatarContentRefusesAnEmojiValue(t *testing.T) {
	d := deskWithRin(t)
	requireKey(t, d.refused(t, "agent", "avatar", "content", "--value", "🦊"), clitext.HostErrAvatarValue)
}

func TestAvatarContentRendersAFrameOfAStoredPicture(t *testing.T) {
	d := deskWithRin(t)
	value := storePicture(t, d, 8, 6)
	got := decoded[pictureContent](t, d.must(t, "agent", "avatar", "content", "--value", value, "--zoom", "100", "--turn", "0", "--x", "0", "--y", "0", "--json"))
	if got.Format != "png" {
		t.Fatalf("format = %q, want png", got.Format)
	}
}

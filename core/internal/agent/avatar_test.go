package agent

import (
	"bytes"
	"errors"
	"image"
	"image/color"
	"image/png"
	"slices"
	"testing"
)

func avatarPNG(t *testing.T, width, height int, shade uint8) []byte {
	t.Helper()
	canvas := image.NewRGBA(image.Rect(0, 0, width, height))
	for y := range height {
		for x := range width {
			canvas.Set(x, y, color.RGBA{R: shade, G: uint8(x), B: uint8(y), A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, canvas); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func refusedReason(t *testing.T, err error) string {
	t.Helper()
	refused, found := errors.AsType[*AvatarRefusedError](err)
	if !found {
		t.Fatalf("error = %v, want an AvatarRefusedError", err)
	}
	return refused.Reason
}

func TestStoreAvatarRefusesWhatIsNotAPicture(t *testing.T) {
	s := newProfileStore(t, "rin")
	_, err := s.StoreAvatar("rin", []byte("plain text, not an image"))
	if got := refusedReason(t, err); got != AvatarRefusedFormat {
		t.Fatalf("reason = %q, want %q", got, AvatarRefusedFormat)
	}
}

func TestStoreAvatarRefusesOversizedSide(t *testing.T) {
	s := newProfileStore(t, "rin")
	_, err := s.StoreAvatar("rin", avatarPNG(t, MaxAvatarSide+1, 1, 0))
	if got := refusedReason(t, err); got != AvatarRefusedSide {
		t.Fatalf("reason = %q, want %q", got, AvatarRefusedSide)
	}
}

func TestStoreAvatarRefusesOversizedFile(t *testing.T) {
	s := newProfileStore(t, "rin")
	content := append(avatarPNG(t, 1, 1, 0), make([]byte, MaxAvatarBytes)...)
	_, err := s.StoreAvatar("rin", content)
	if got := refusedReason(t, err); got != AvatarRefusedBytes {
		t.Fatalf("reason = %q, want %q", got, AvatarRefusedBytes)
	}
}

func TestStoreAvatarSameBytesGiveSameValue(t *testing.T) {
	s := newProfileStore(t, "rin")
	content := avatarPNG(t, 2, 2, 7)
	first, err := s.StoreAvatar("rin", content)
	if err != nil {
		t.Fatalf("first store: %v", err)
	}
	second, err := s.StoreAvatar("rin", content)
	if err != nil {
		t.Fatalf("second store: %v", err)
	}
	if first != second {
		t.Fatalf("values differ: %q then %q", first, second)
	}
	versions, err := s.AvatarVersions("rin")
	if err != nil {
		t.Fatalf("versions: %v", err)
	}
	if len(versions) != 1 {
		t.Fatalf("versions = %d, want 1 after storing the same picture twice", len(versions))
	}
}

func TestAvatarVersionsKeepAtMostTwentyAndNeverTheCurrentOne(t *testing.T) {
	s := newProfileStore(t, "rin")
	current, err := s.StoreAvatar("rin", avatarPNG(t, 1, 1, 0))
	if err != nil {
		t.Fatalf("store current: %v", err)
	}
	if err = s.SetAvatar("rin", current); err != nil {
		t.Fatalf("set current: %v", err)
	}
	for shade := 1; shade <= MaxAvatarVersions+3; shade++ {
		if _, err = s.StoreAvatar("rin", avatarPNG(t, 1, 1, uint8(shade))); err != nil {
			t.Fatalf("store %d: %v", shade, err)
		}
	}
	versions, err := s.AvatarVersions("rin")
	if err != nil {
		t.Fatalf("versions: %v", err)
	}
	if len(versions) != MaxAvatarVersions {
		t.Fatalf("versions = %d, want %d", len(versions), MaxAvatarVersions)
	}
	values := make([]string, 0, len(versions))
	for index := range versions {
		values = append(values, versions[index].Value)
	}
	if !slices.Contains(values, current) {
		t.Fatalf("the current avatar %q was dropped from %v", current, values)
	}
}

func TestAvatarVersionsNewestFirst(t *testing.T) {
	s := newProfileStore(t, "rin")
	older, err := s.StoreAvatar("rin", avatarPNG(t, 1, 1, 1))
	if err != nil {
		t.Fatalf("store older: %v", err)
	}
	newer, err := s.StoreAvatar("rin", avatarPNG(t, 1, 1, 2))
	if err != nil {
		t.Fatalf("store newer: %v", err)
	}
	versions, err := s.AvatarVersions("rin")
	if err != nil {
		t.Fatalf("versions: %v", err)
	}
	if len(versions) != 2 || versions[0].Value != newer || versions[1].Value != older {
		t.Fatalf("versions = %+v, want %q then %q", versions, newer, older)
	}
}

func TestSetAvatarFrameRefusesOutOfBoundsOffsets(t *testing.T) {
	s := newProfileStore(t, "rin")
	value := pictureAvatar(t, s, "rin")
	err := s.SetAvatarFrame("rin", AvatarFrame{Zoom: 100, Turn: 0, X: 50, Y: 0})
	assertProfileValueField(t, err, "x")
	err = s.SetAvatarFrame("rin", AvatarFrame{Zoom: 150, Turn: 0, X: 0, Y: -60})
	assertProfileValueField(t, err, "y")
	if got, _ := s.Get("rin"); got.AvatarFrame != nil || got.Avatar != value {
		t.Fatalf("a refused frame was written: %+v", got)
	}
}

func TestSetAvatarFrameRefusesBadZoomAndTurn(t *testing.T) {
	s := newProfileStore(t, "rin")
	pictureAvatar(t, s, "rin")
	assertProfileValueField(t, s.SetAvatarFrame("rin", AvatarFrame{Zoom: 99, Turn: 0}), "zoom")
	assertProfileValueField(t, s.SetAvatarFrame("rin", AvatarFrame{Zoom: 100, Turn: 45}), "turn")
}

func TestSetAvatarFrameIsStoredAndClearedByANewValue(t *testing.T) {
	s := newProfileStore(t, "rin")
	pictureAvatar(t, s, "rin")
	frame := AvatarFrame{Zoom: 120, Turn: 90, X: 5, Y: -5}
	if err := s.SetAvatarFrame("rin", frame); err != nil {
		t.Fatalf("set frame: %v", err)
	}
	got, _ := s.Get("rin")
	if got.AvatarFrame == nil || *got.AvatarFrame != frame {
		t.Fatalf("frame = %+v, want %+v", got.AvatarFrame, frame)
	}
	next, err := s.StoreAvatar("rin", avatarPNG(t, 3, 3, 200))
	if err != nil {
		t.Fatalf("store next: %v", err)
	}
	if err := s.SetAvatar("rin", next); err != nil {
		t.Fatalf("set next: %v", err)
	}
	got, _ = s.Get("rin")
	if got.AvatarFrame != nil {
		t.Fatalf("frame survived a new avatar: %+v", got.AvatarFrame)
	}
}

func TestSetAvatarFrameNeedsAPicture(t *testing.T) {
	s := newProfileStore(t, "rin")
	if err := s.SetAvatar("rin", "🦊"); err != nil {
		t.Fatalf("set emoji: %v", err)
	}
	assertProfileValueField(t, s.SetAvatarFrame("rin", AvatarFrame{Zoom: 100}), "avatar")
}

func TestReadAvatarRefusesAValueThatIsNotStored(t *testing.T) {
	s := newProfileStore(t, "rin")
	for _, value := range []string{"../rin.png", "a/b.png", "x:y:z", ""} {
		_, err := s.ReadAvatar(value)
		if got := refusedReason(t, err); got != AvatarRefusedValue {
			t.Fatalf("ReadAvatar(%q) reason = %q, want %q", value, got, AvatarRefusedValue)
		}
	}
}

func TestDeleteAnAgentWhoseAvatarIsNotAStoredPicture(t *testing.T) {
	for _, avatar := range []string{"../escape", "bank:pictures:abc", "🙂"} {
		s := newProfileStore(t, "rin")
		if err := s.SetAvatar("rin", avatar); err != nil {
			t.Fatalf("set avatar %q: %v", avatar, err)
		}
		if err := s.SetDefault("rin"); err != nil {
			t.Fatalf("set default: %v", err)
		}
		if err := s.Delete("rin"); err != nil {
			t.Fatalf("delete with avatar %q: %v", avatar, err)
		}
		if name, err := s.Default(); err != nil || name != "" {
			t.Fatalf("default after the delete with avatar %q = %q, %v", avatar, name, err)
		}
	}
}

func TestAvatarsFolderIsNotAnAgent(t *testing.T) {
	s := newProfileStore(t, "rin")
	if _, err := s.StoreAvatar("rin", avatarPNG(t, 1, 1, 9)); err != nil {
		t.Fatalf("store: %v", err)
	}
	agents, err := s.List()
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	for index := range agents {
		if agents[index].Name == avatarsDir {
			t.Fatalf("the pictures folder is listed as agent %q", avatarsDir)
		}
	}
	if validateName(avatarsDir) {
		t.Fatalf("validateName(%q) accepted the pictures folder", avatarsDir)
	}
}

func TestRenderAvatarFrameKeepsTheCircleSquare(t *testing.T) {
	source := avatarPNG(t, 40, 20, 3)
	for _, turn := range []int{0, 90, 180, 270} {
		framed, err := RenderAvatarFrame(source, AvatarFrame{Zoom: 120, Turn: turn, X: 5, Y: -5})
		if err != nil {
			t.Fatalf("turn %d: %v", turn, err)
		}
		decoded, err := png.Decode(bytes.NewReader(framed))
		if err != nil {
			t.Fatalf("turn %d: output is not a png: %v", turn, err)
		}
		bounds := decoded.Bounds()
		if bounds.Dx() != bounds.Dy() {
			t.Fatalf("turn %d: output %v is not square", turn, bounds)
		}
	}
}

func TestRenderAvatarFrameRefusesInvalidFrame(t *testing.T) {
	_, err := RenderAvatarFrame(avatarPNG(t, 4, 4, 0), AvatarFrame{Zoom: 500})
	if err == nil {
		t.Fatalf("an invalid frame was rendered")
	}
}

func pictureAvatar(t *testing.T, s *Store, name string) string {
	t.Helper()
	value, err := s.StoreAvatar(name, avatarPNG(t, 8, 8, 40))
	if err != nil {
		t.Fatalf("store picture: %v", err)
	}
	if err := s.SetAvatar(name, value); err != nil {
		t.Fatalf("set picture: %v", err)
	}
	return value
}

func assertProfileValueField(t *testing.T, err error, field string) {
	t.Helper()
	valueErr, found := errors.AsType[*ProfileValueError](err)
	if !found {
		t.Fatalf("error = %v, want a ProfileValueError", err)
	}
	if valueErr.Field != field {
		t.Fatalf("field = %q, want %q", valueErr.Field, field)
	}
}

func TestRenderAvatarFrameKeepsOnePixelOfTheSmallestPicture(t *testing.T) {
	rendered, err := RenderAvatarFrame(avatarPNG(t, 1, 1, 9), AvatarFrame{Zoom: maxFrameZoom})
	if err != nil {
		t.Fatal(err)
	}
	config, err := png.DecodeConfig(bytes.NewReader(rendered))
	if err != nil || config.Width != 1 || config.Height != 1 {
		t.Fatalf("rendered = %dx%d, %v, want 1x1", config.Width, config.Height, err)
	}
}

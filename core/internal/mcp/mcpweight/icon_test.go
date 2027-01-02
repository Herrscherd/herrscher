package mcpweight

import (
	"encoding/base64"
	"net/url"
	"strings"
	"testing"
)

const simpleSVG = `<svg xmlns="http://www.w3.org/2000/svg"><circle r="4"/></svg>`

func base64Icon(text string) string {
	return svgDataPrefix + ";base64," + base64.StdEncoding.EncodeToString([]byte(text))
}

func percentIcon(text string) string {
	return svgDataPrefix + "," + url.PathEscape(text)
}

func TestIconOfAcceptsABase64SVG(t *testing.T) {
	if got := iconOf([]icon{{Src: base64Icon(simpleSVG)}}); got != simpleSVG {
		t.Fatalf("iconOf() = %q, want the SVG", got)
	}
}

func TestIconOfAcceptsAPercentEncodedSVG(t *testing.T) {
	if got := iconOf([]icon{{Src: percentIcon(simpleSVG)}}); got != simpleSVG {
		t.Fatalf("iconOf() = %q, want the SVG", got)
	}
}

func TestIconOfKeepsTheFirstUsableIcon(t *testing.T) {
	if got := iconOf([]icon{{Src: "https://example.test/a.svg"}, {Src: base64Icon(simpleSVG)}}); got != simpleSVG {
		t.Fatalf("iconOf() = %q, want the second icon", got)
	}
}

func TestIconOfRefusesAnIconTooLargeOnceDecoded(t *testing.T) {
	huge := "<svg>" + strings.Repeat("a", maxIconBytes) + "</svg>"
	if got := iconOf([]icon{{Src: base64Icon(huge)}}); got != "" {
		t.Fatalf("iconOf() kept an oversized icon of %d bytes", len(got))
	}
}

func TestIconOfRefusesAnIconWhoseEncodingIsTooLarge(t *testing.T) {
	huge := percentIcon("<svg>" + strings.Repeat("%", maxIconURILen) + "</svg>")
	if got := iconOf([]icon{{Src: huge}}); got != "" {
		t.Fatal("iconOf() read an icon whose encoding exceeds the limit")
	}
}

func TestIconOfRefusesAPNG(t *testing.T) {
	if got := iconOf([]icon{{Src: "data:image/png;base64,iVBORw0KGgo="}}); got != "" {
		t.Fatalf("iconOf() = %q, want no icon for a PNG", got)
	}
}

func TestIconOfRefusesAnHTTPIcon(t *testing.T) {
	if got := iconOf([]icon{{Src: "https://example.test/logo.svg"}}); got != "" {
		t.Fatalf("iconOf() = %q, want no icon for a remote URL", got)
	}
}

func TestIconOfRefusesASVGWithoutAnSVGRoot(t *testing.T) {
	if got := iconOf([]icon{{Src: percentIcon("just text")}}); got != "" {
		t.Fatalf("iconOf() = %q, want no icon without an svg root", got)
	}
}

func TestIconOfRefusesUnsafeMarkup(t *testing.T) {
	unsafe := map[string]string{
		"other root":        `<html><svg/></html>`,
		"broken markup":     `<svg><path></svg>`,
		"script":            `<svg><script>alert(1)</script></svg>`,
		"foreignObject":     `<svg><foreignObject></foreignObject></svg>`,
		"event handler":     `<svg onload="alert(1)"></svg>`,
		"external href":     `<svg><image href="https://example.test/x.png"/></svg>`,
		"external url":      `<svg><rect fill="url(https://example.test/p.svg#a)"/></svg>`,
		"data href":         `<svg><use href="data:image/svg+xml,x"/></svg>`,
		"quoted external":   `<svg><use href='https://example.test/x.svg'/></svg>`,
		"bare url function": `<svg><rect fill="url(evil.svg)"/></svg>`,
	}
	for name, text := range unsafe {
		if got := iconOf([]icon{{Src: base64Icon(text)}}); got != "" {
			t.Fatalf("%s: iconOf() = %q, want the icon refused", name, got)
		}
	}
}

func TestIconOfKeepsLocalReferences(t *testing.T) {
	local := `<svg><defs><path id="a"/></defs><use href="#a"/><rect fill="url(#a)"/></svg>`
	if got := iconOf([]icon{{Src: base64Icon(local)}}); got != local {
		t.Fatalf("iconOf() = %q, want the local references kept", got)
	}
}

package contextwindow

import "testing"

func TestEstimateTokensRoundsUpAtFourBytesPerToken(t *testing.T) {
	tests := []struct {
		text string
		want int
	}{
		{text: "", want: 0},
		{text: "a", want: 1},
		{text: "abcd", want: 1},
		{text: "abcde", want: 2},
	}
	for _, tt := range tests {
		if got := EstimateTokens(tt.text); got != tt.want {
			t.Fatalf("EstimateTokens(%q) = %d, want %d", tt.text, got, tt.want)
		}
	}
}

func TestBytesForTokensFitsExactlyTheEstimate(t *testing.T) {
	for _, tokens := range []int{1, 2, 7, 250} {
		size := BytesForTokens(tokens)
		if got := EstimateBytes(size); got != tokens {
			t.Fatalf("EstimateBytes(BytesForTokens(%d)) = %d, want %d", tokens, got, tokens)
		}
		if got := EstimateBytes(size + 1); got != tokens+1 {
			t.Fatalf("one byte past BytesForTokens(%d) must cost one more token, got %d", tokens, got)
		}
	}
}

func TestBytesForTokensNonPositiveIsZero(t *testing.T) {
	for _, tokens := range []int{0, -1, -250} {
		if got := BytesForTokens(tokens); got != 0 {
			t.Fatalf("BytesForTokens(%d) = %d, want 0", tokens, got)
		}
	}
}

func TestCutTokensEndsAtALineBreakOrKeepsNothing(t *testing.T) {
	tests := []struct {
		name   string
		text   string
		tokens int
		want   string
	}{
		{name: "no tokens", text: "line\nnext", tokens: 0, want: ""},
		{name: "fits whole", text: "short", tokens: 10, want: "short"},
		{name: "line break inside the cap", text: "abc\ndefghij", tokens: 1, want: "abc"},
		{name: "line break exactly at the cap", text: "line\nnext", tokens: 1, want: "line"},
		{name: "first line too long", text: "abcdefgh\nij", tokens: 1, want: ""},
		{name: "single long line", text: "aéé", tokens: 1, want: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CutTokens(tt.text, tt.tokens); got != tt.want {
				t.Fatalf("CutTokens(%q, %d) = %q, want %q", tt.text, tt.tokens, got, tt.want)
			}
		})
	}
}

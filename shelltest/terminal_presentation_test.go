//go:build !windows

package shelltest_test

import (
	"slices"
	"strings"
	"testing"
)

func TestNativeTerminalControlPresentation(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, sequence string
		lines          []string
	}{
		{
			name:     "ASCII designation",
			sequence: "\x1b(Bq",
			lines:    []string{"q"},
		},
		{
			name:     "DEC graphics",
			sequence: "\x1b(0q\x1b(B",
			lines:    nil,
		},
		{
			name:     "unsupported inactive designation",
			sequence: "\x1b)0q",
			lines:    nil,
		},
		{
			name:     "shift out",
			sequence: "\x0eq",
			lines:    nil,
		},
		{
			name:     "shift in",
			sequence: "\x0fq",
			lines:    nil,
		},
		{
			name:     "reset does not restore lost truth",
			sequence: "\x1b(0q\x1bcq",
			lines:    nil,
		},
		{
			name:     "restore over deferred wrap",
			sequence: "x\x1b7\x1b[160Gq\x1b8y",
			lines:    []string{"xy" + strings.Repeat(" ", 157) + "q"},
		},
		{
			name:     "ordinary reset",
			sequence: "x\x1bcq",
			lines:    []string{"q"},
		},
		{
			name:     "ordinary erase",
			sequence: "x\x1b[2J\x1b[Hq",
			lines:    []string{"q"},
		},
		{
			name:     "private erase",
			sequence: "x\x1b[?2Jq",
			lines:    nil,
		},
		{
			name:     "extra cursor parameter",
			sequence: "x\x1b[1;2Cq",
			lines:    nil,
		},
		{
			name:     "information separator",
			sequence: "x\x1cq",
			lines:    []string{"xq"},
		},
		{
			name:     "conceal",
			sequence: "x\x1b[8mq",
			lines:    nil,
		},
		{
			name:     "indexed color eight",
			sequence: "x\x1b[38;5;8mq",
			lines:    []string{"xq"},
		},
		{
			name:     "RGB color eight",
			sequence: "x\x1b[48;2;8;8;8mq",
			lines:    []string{"xq"},
		},
		{
			name:     "modify other keys",
			sequence: "x\x1b[>4;1mq",
			lines:    []string{"xq"},
		},
		{
			name:     "title",
			sequence: "x\x1b]0;title\x07q",
			lines:    []string{"xq"},
		},
		{
			name:     "hyperlink",
			sequence: "x\x1b]8;;https://example.invalid\x1b\\q",
			lines:    []string{"xq"},
		},
		{
			name:     "unknown OSC",
			sequence: "x\x1b]52;c;abc\x07q",
			lines:    nil,
		},
		{
			name:     "DCS",
			sequence: "x\x1bPq\x1b\\q",
			lines:    nil,
		},
		{
			name:     "abandoned CSI",
			sequence: "x\x1b[1\x18q",
			lines:    nil,
		},
		{
			name:     "UTF8 C1",
			sequence: "x\u0085q",
			lines:    nil,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assertHeldScreen(t, tc.sequence, tc.lines)
			var fragmented strings.Builder
			for i := range len(tc.sequence) {
				byteSequence := terminalPrintf(tc.sequence[i : i+1])
				fragmented.WriteString(byteSequence)
			}
			sequenceText := fragmented.String()
			got := heldScreen(t, sequenceText)
			if (got == nil) != (tc.lines == nil) || !slices.Equal(got, tc.lines) {
				t.Fatalf("separate writes: screen = %#v, want %#v", got, tc.lines)
			}
		})
	}
}

// The controller reports terminal presentation, not the raw output transcript.
func TestNativeTerminalPresentation(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, sequence string
		want           []string
	}{
		{
			name:     "live redraw",
			sequence: "prompt> abc\rprompt> abd\r\n\x1b[2Knext\r\n",
			want:     []string{"prompt> abd", "next"},
		},
		{
			name:     "unknown control",
			sequence: "\x1b[999z",
			want:     nil,
		},
		{
			name:     "meta input mode",
			sequence: "before\x1b[?1034h after\x1b[?1034l",
			want:     []string{"before after"},
		},
		{
			name:     "keyboard protocol",
			sequence: "ab\x1b[scd\x1b[?uX\x1b[=5uY\x1b[>5uZ\x1b[<u",
			want:     []string{"abcdXYZ"},
		},
		{
			name:     "cursor style",
			sequence: "before\x1b[2 q after",
			want:     []string{"before after"},
		},
		{
			name:     "wide UTF8",
			sequence: "\u754c",
			want:     []string{"\u754c"},
		},
		{
			name:     "incomplete UTF8",
			sequence: "\xc3",
			want:     nil,
		},
		{
			name:     "unestablished cluster width",
			sequence: "\U0001f468\u200d\U0001f4bb",
			want:     nil,
		},
		{
			name:     "ambiguous width",
			sequence: "\u00b7",
			want:     nil,
		},
		{
			name:     "unavailable after reset",
			sequence: "\x1b[999z\x1bcvisible",
			want:     nil,
		},
		{
			name:     "restored primary",
			sequence: "primary\x1b[?1049h\x1b[Halt\x1b[?1049l",
			want:     []string{"primary"},
		},
		{
			name:     "active alternate",
			sequence: "primary\x1b[?1049h\x1b[Hsecond",
			want:     []string{"second"},
		},
		{
			name:     "oversize OSC",
			sequence: "\x1b]0;" + strings.Repeat("x", 4097) + "\a",
			want:     nil,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assertHeldScreen(t, tc.sequence, tc.want)
		})
	}
}

// Native writes divide a UTF-8 code point and an unestablished grapheme.
// ScreenLines must distinguish complete text from unavailable presentation.
func TestNativeTerminalFragmentedUnicode(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, first, last string
		want              []string
	}{
		{
			name:  "UTF8",
			first: "\xe7",
			last:  "\x95\x8c",
			want:  []string{"\u754c"},
		},
		{
			name:  "cluster",
			first: "\U0001f468",
			last:  "\u200d\U0001f4bb",
			want:  nil,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			got := heldScreen(t, terminalPrintf(tc.first)+"sleep .05\n"+terminalPrintf(tc.last))
			if (got == nil) != (tc.want == nil) || !slices.Equal(got, tc.want) {
				t.Fatalf("fragmented screen = %#v, want %#v", got, tc.want)
			}
		})
	}
}

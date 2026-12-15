//go:build !windows

package shelltest_test

import (
	"math"
	"strconv"
	"strings"
	"testing"
)

func TestTerminalOutputKeepsWideGlyphHalvesTogether(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		input string
		want  []string
	}{
		{
			name:  "overwrite leading half",
			input: "\u754cX\rA",
			want:  []string{"A X"},
		},
		{
			name:  "overwrite continuation half",
			input: "\u754c\x1b[2GZ",
			want:  []string{" Z"},
		},
		{
			name:  "erase leading half",
			input: "\u754cX\x1b[1G\x1b[1X",
			want:  []string{"  X"},
		},
		{
			name:  "erase continuation half",
			input: "\u754cX\x1b[2G\x1b[1X",
			want:  []string{"  X"},
		},
		{
			name:  "erase line cutting wide glyph",
			input: "\u754cX\x1b[1;2H\x1b[1K",
			want:  []string{"  X"},
		},
		{
			name:  "insert before wide glyph",
			input: "a\u754cb\x1b[2G\x1b[1@",
			want:  []string{"a \u754cb"},
		},
		{
			name:  "insert inside wide glyph",
			input: "a\u754cb\x1b[3G\x1b[1@",
			want:  []string{"a   b"},
		},
		{
			name:  "delete leading half",
			input: "a\u754cb\x1b[2G\x1b[1P",
			want:  []string{"a b"},
		},
		{
			name:  "delete continuation half",
			input: "a\u754cb\x1b[3G\x1b[1P",
			want:  []string{"a b"},
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			assertHeldScreen(t, test.input, test.want)
		})
	}
}

func TestTerminalOutputClipsWideGlyphAtRightEdge(t *testing.T) {
	t.Parallel()
	// Inserting one cell drops the continuation at the right edge.
	input := strings.Repeat("a", 158) + "\u754c\x1b[1G\x1b[1@"
	assertHeldScreen(t, input, []string{" " + strings.Repeat("a", 158)})
}

func TestTerminalOutputClipsWideGlyphAtLastColumnWithoutAutowrap(t *testing.T) {
	t.Parallel()
	input := "\x1b[?7l" + strings.Repeat("a", 159) + "\u754c"
	assertHeldScreen(t, input, nil)
}

func TestTerminalOutputWrapsWideGlyphAtLastColumn(t *testing.T) {
	t.Parallel()
	input := strings.Repeat("a", 159) + "\u754c"
	assertHeldScreen(t, input, []string{strings.Repeat("a", 159), "\u754c"})
}

func TestTerminalOutputEraseScrollbackPreservesVisibleGrid(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, input string
		want        []string
	}{
		{
			name:  "scrollback",
			input: "live\x1b[3J",
			want:  []string{"live"},
		},
		{
			name:  "display",
			input: "live\x1b[3J\x1b[2J",
			want:  []string{},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			assertHeldScreen(t, test.input, test.want)
		})
	}
}

func TestTerminalOutputClampsMaximumCSIDisplacement(t *testing.T) {
	t.Parallel()
	// Regression for the Linux amd64 panic where adding a maximum-integer
	// cursor displacement overflowed before the clamp.
	maximum := strconv.Itoa(math.MaxInt)
	input := "\x1b[2;2H\x1b[" + maximum + "CX"
	assertHeldScreen(t, input, []string{"", strings.Repeat(" ", 159) + "X"})
}

func TestTerminalOutputMaximumCSIParametersDoNotOverflow(t *testing.T) {
	t.Parallel()
	maximum := strconv.Itoa(math.MaxInt)
	inputs := []string{
		"\x1b[" + maximum + "A",
		"\x1b[" + maximum + "B",
		"\x1b[" + maximum + "C",
		"\x1b[" + maximum + "D",
		"\x1b[" + maximum + "E",
		"\x1b[" + maximum + "F",
		"\x1b[" + maximum + "G",
		"\x1b[" + maximum + "d",
		"\x1b[" + maximum + ";" + maximum + "H",
		"\x1b[2;2H\x1b[" + maximum + "X",
		"\x1b[2;2H\x1b[" + maximum + "@",
		"\x1b[2;2H\x1b[" + maximum + "P",
		"\x1b[" + maximum + "S",
		"\x1b[" + maximum + "T",
		"\x1b[" + maximum + "L",
		"\x1b[" + maximum + "M",
		"\x1b[" + maximum + ";" + maximum + "r",
	}
	for _, input := range inputs {
		t.Run(input, func(t *testing.T) {
			t.Parallel()
			sequence := terminalPrintf(input)
			lines := heldScreen(t, sequence)
			if len(lines) != 0 {
				t.Fatalf("screen = %#v, want empty or unavailable", lines)
			}
		})
	}
}

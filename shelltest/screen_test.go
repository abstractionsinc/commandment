//go:build !windows

package shelltest_test

import (
	"math"
	"strconv"
	"strings"
	"testing"
)

func TestTerminalOutputPreservesCharacterAndLineEditSemantics(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		input string
		want  []string
	}{
		{
			name:  "insert characters",
			input: "abc\x1b[1G\x1b[2@",
			want:  []string{"  abc"},
		},
		{
			name:  "delete characters",
			input: "abcdef\x1b[2G\x1b[2P",
			want:  []string{"adef"},
		},
		{
			name:  "erase characters",
			input: "abcdef\x1b[2G\x1b[2X",
			want:  []string{"a  def"},
		},
		{
			name:  "insert lines",
			input: "one\r\ntwo\r\nthree\x1b[1;1H\x1b[1L",
			want:  []string{"", "one", "two", "three"},
		},
		{
			name:  "delete lines",
			input: "one\r\ntwo\r\nthree\x1b[2;1H\x1b[1M",
			want:  []string{"one", "three"},
		},
		{
			name:  "scroll up",
			input: "one\r\ntwo\r\nthree\x1b[1S",
			want:  []string{"two", "three"},
		},
		{
			name:  "scroll down",
			input: "one\r\ntwo\r\nthree\x1b[1T",
			want:  []string{"", "one", "two", "three"},
		},
		{
			name:  "reverse index at top",
			input: "one\r\ntwo\r\nthree\x1b[1;1H\x1bM",
			want:  []string{"", "one", "two", "three"},
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			assertHeldScreen(t, test.input, test.want)
		})
	}
}

func TestTerminalOutputEraseDisplayModes(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name  string
		input string
		want  []string
	}{
		{
			name:  "cursor to end",
			input: "one\r\ntwo\r\nthree\x1b[2;2H\x1b[J",
			want:  []string{"one", "t"},
		},
		{
			name:  "start to cursor",
			input: "one\r\ntwo\r\nthree\x1b[2;2H\x1b[1J",
			want:  []string{"", "  o", "three"},
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			assertHeldScreen(t, test.input, test.want)
		})
	}
}

// An erase mode outside the supported set makes the reconstructed screen
// uncertain instead of silently preserving stale content.
func TestTerminalOutputRejectsUnknownEraseDisplayMode(t *testing.T) {
	t.Parallel()
	assertHeldScreen(t, "visible\x1b[9J", nil)
}

func TestTerminalOutputReverseIndexMovesCursorWithinScrollRegion(t *testing.T) {
	t.Parallel()
	assertHeldScreen(t, "one\r\ntwo\x1b[2;1H\x1bMX", []string{"Xne", "two"})
}

func TestTerminalOutputPreservesDeferredWrapAcrossEraseScrollback(t *testing.T) {
	t.Parallel()
	assertTerminalReplyAcrossWrites(t, "\x1b[1;160HX\x1b[3JY\x1b[6n", "\x1b[2;2R")
}

func assertTerminalReplyAcrossWrites(t *testing.T, sequence, want string) {
	t.Helper()
	assertTerminalReplies(t, []terminalReplyCase{{
		sequence: sequence,
		want:     want,
	}, {
		sequence:       sequence,
		want:           want,
		separateWrites: true,
	}})
}

func TestTerminalOutputVisibleEraseCancelsDeferredWrap(t *testing.T) {
	t.Parallel()
	assertTerminalReplies(t, []terminalReplyCase{{
		sequence: "\x1b[1;160HX\x1b[2JY\x1b[6n",
		want:     "\x1b[1;160R",
	}})
}

func TestTerminalOutputTabAtDeferredWrapWrapsBeforeTabStop(t *testing.T) {
	t.Parallel()
	assertTerminalReplyAcrossWrites(t, "\x1b[3;160HX\tY\x1b[6n", "\x1b[4;2R")
}

func TestTerminalOutputTabOutsideDeferredWrapUsesNextStop(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "first column",
			input: "\x1b[1;1H\t\x1b[6n",
			want:  "\x1b[1;9R",
		},
		{
			name:  "inside stop",
			input: "\x1b[1;5H\t\x1b[6n",
			want:  "\x1b[1;9R",
		},
		{
			name:  "last stop clamped",
			input: "\x1b[1;153H\t\x1b[6n",
			want:  "\x1b[1;160R",
		},
		{
			name:  "autowrap disabled at edge",
			input: "\x1b[?7l\x1b[1;160HX\t\x1b[6n",
			want:  "\x1b[1;160R",
		},
		{
			name:  "bottom margin scroll",
			input: "\x1b[48;160HX\tY\x1b[6n",
			want:  "\x1b[48;2R",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			assertTerminalReplies(t, []terminalReplyCase{{
				sequence: test.input,
				want:     test.want,
			}})
		})
	}
}

func TestTerminalOutputDistinguishesAlternateBufferCursorEffects(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name  string
		input string
		want  string
	}{
		{
			name:  "mixed 1049 and 47 restores the 1049 cursor",
			input: "\x1b[3;7H\x1b[?1049h\x1b[8;11H\x1b[?47l\x1b[?1049l\x1b[6n",
			want:  "\x1b[3;7R",
		},
		{
			name:  "mixed 1049 and 1047 restores the 1049 cursor",
			input: "\x1b[3;7H\x1b[?1049h\x1b[8;11H\x1b[?1047l\x1b[?1049l\x1b[6n",
			want:  "\x1b[3;7R",
		},
		{
			name:  "plain 47 does not save or restore the cursor",
			input: "\x1b[3;7H\x1b[?47h\x1b[8;11H\x1b[?47l\x1b[6n",
			want:  "\x1b[8;11R",
		},
		{
			name:  "plain 1047 does not restore the cursor",
			input: "\x1b[3;7H\x1b[?1047h\x1b[8;11H\x1b[?1047l\x1b[6n",
			want:  "\x1b[8;11R",
		},
		{
			name:  "plain 1049 restores its saved cursor",
			input: "\x1b[3;7H\x1b[?1049h\x1b[8;11H\x1b[?1049l\x1b[6n",
			want:  "\x1b[3;7R",
		},
		{
			name:  "repeated 1049 entry saves the later cursor",
			input: "\x1b[3;7H\x1b[?1049h\x1b[8;11H\x1b[?1049h\x1b[9;13H\x1b[?1049l\x1b[6n",
			want:  "\x1b[8;11R",
		},
		{
			name:  "repeated 1049 exit restores the same cursor",
			input: "\x1b[3;7H\x1b[?1049h\x1b[8;11H\x1b[?1049l\x1b[?1049l\x1b[6n",
			want:  "\x1b[3;7R",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			assertTerminalReplies(t, []terminalReplyCase{{
				sequence: test.input,
				want:     test.want,
			}})
		})
	}
}

func TestTerminalOutputAlternateBufferCursorEffectsAcrossWrites(t *testing.T) {
	t.Parallel()
	sequence := "\x1b[3;7H\x1b[?1049h\x1b[8;11H\x1b[?47l\x1b[?1049l\x1b[6n"
	assertTerminalReplies(t, []terminalReplyCase{{
		sequence:       sequence,
		want:           "\x1b[3;7R",
		separateWrites: true,
	}})
}

func TestTerminalOutput1047ExitClearsAlternatePresentation(t *testing.T) {
	t.Parallel()
	assertHeldScreen(t, "\x1b[?1047h"+strings.Repeat("a", 4)+"\x1b[?1047l\x1b[?47h", []string{})
}

// Xterm preserves deferred autowrap across cell-erasing ED0/ED1 and every EL
// mode; only ED2 resets it. A model that cancels wrap here publishes a false
// next-line position.
func TestTerminalOutputEraseModesPreserveDeferredWrapExceptClearScreen(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name     string
		sequence string
		want     string
	}{
		{
			name:     "ED0",
			sequence: "\x1b[1;160HX\x1b[0JY\x1b[6n",
			want:     "\x1b[2;2R",
		},
		{
			name:     "ED1",
			sequence: "\x1b[1;160HX\x1b[1JY\x1b[6n",
			want:     "\x1b[2;2R",
		},
		{
			name:     "EL0",
			sequence: "\x1b[1;160HX\x1b[0KY\x1b[6n",
			want:     "\x1b[2;2R",
		},
		{
			name:     "EL1",
			sequence: "\x1b[1;160HX\x1b[1KY\x1b[6n",
			want:     "\x1b[2;2R",
		},
		{
			name:     "EL2",
			sequence: "\x1b[1;160HX\x1b[2KY\x1b[6n",
			want:     "\x1b[2;2R",
		},
		{
			name:     "ED2 resets",
			sequence: "\x1b[1;160HX\x1b[2JY\x1b[6n",
			want:     "\x1b[1;160R",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			assertTerminalReplyAcrossWrites(t, test.sequence, test.want)
		})
	}
}

// Xterm's default tab preserves a deferred wrap and column; only the next
// printable realizes the wrap.
func TestTerminalOutputTabAtDeferredWrapPreservesWrapForCursorQuery(t *testing.T) {
	t.Parallel()
	assertTerminalReplyAcrossWrites(t, "\x1b[3;160HX\t\x1b[6n", "\x1b[3;160R")
}

// Line insertion/deletion outside the scroll region has no effect and does not
// cancel deferred autowrap.
func TestTerminalOutputLineEditOutsideRegionPreservesDeferredWrap(t *testing.T) {
	t.Parallel()
	for _, sequence := range []string{
		"\x1b[5;10r\x1b[1;160HX\x1b[1LZ\x1b[6n",
		"\x1b[5;10r\x1b[1;160HX\x1b[1MZ\x1b[6n",
	} {
		assertTerminalReplyAcrossWrites(t, sequence, "\x1b[2;2R")
	}
}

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

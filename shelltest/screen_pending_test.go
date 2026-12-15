//go:build !windows

package shelltest_test

import (
	"strings"
	"testing"
)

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

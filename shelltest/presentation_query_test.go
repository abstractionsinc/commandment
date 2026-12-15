//go:build !windows

package shelltest_test

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/shelltest"
)

type terminalReplyCase struct {
	sequence, want string
	separateWrites bool
}

// The controlled native display program receives actual terminal replies on its
// inherited terminal input and writes them to a separate test-owned file. The
// test does not inspect the terminal parser or substitute a reply callback.
func assertTerminalReplies(t *testing.T, cases []terminalReplyCase) {
	t.Helper()
	var script, want strings.Builder
	directory := t.TempDir()
	record := filepath.Join(directory, "terminal-replies")
	// These scenarios use edge coordinates. Check the actual native PTY size
	// rather than assume that the test runtime has the required geometry.
	script.WriteString("[[ $(stty size) == '48 160' ]] || exit 98\n")
	for _, test := range cases {
		resetSequence := terminalPrintf("\x1bc")
		script.WriteString(resetSequence)
		if test.separateWrites {
			for _, b := range []byte(test.sequence) {
				byteSequence := terminalPrintf(string([]byte{b}))
				script.WriteString(byteSequence)
			}
		} else {
			querySequence := terminalPrintf(test.sequence)
			script.WriteString(querySequence)
		}
		quoted := shellQuote(record)
		fmt.Fprintf(&script, "LC_ALL=C IFS= read -r -s -N %d -t 5 reply || exit 99\nprintf '%%s\\n' \"$reply\" >> %s\n", len(test.want), quoted)
		want.WriteString(test.want + "\n")
	}
	presentation := script.String()
	target := presentationTarget(t, presentation, queriesBeforeCompletion)
	app := completionApplication(t)
	input := shelltest.Input{
		BeforeCursor: "alienctl re",
	}
	shelltest.Complete(t, app, target, input)
	got, err := os.ReadFile(record) //nolint:gosec // Test-owned native reply record.
	if err != nil || string(got) != want.String() {
		expected := want.String()
		t.Fatalf("actual terminal replies = %q, %v; want %q", got, err, expected)
	}
}

func TestNativeTerminalAnswersStatusCursorAndGeometryQueries(t *testing.T) {
	t.Parallel()
	cases := []terminalReplyCase{
		{
			sequence: "\x1b[5n",
			want:     "\x1b[0n",
		},
		{
			sequence: "abc\x1b[6n\x1b[18t",
			want:     "\x1b[1;4R\x1b[8;48;160t",
		},
		{
			sequence: strings.Repeat("a", 160) + "\x1b[6nb\x1b[6n",
			want:     "\x1b[1;160R\x1b[2;2R",
		},
		{
			sequence: "\x1b[1;160HX\x1b[3JY\x1b[6n",
			want:     "\x1b[2;2R",
		},
		{
			sequence: "\x1b[3;160HX\tY\x1b[6n",
			want:     "\x1b[4;2R",
		},
	}
	assertTerminalReplies(t, cases)
}

//go:build !windows

package shelltest_test

import (
	"testing"
)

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

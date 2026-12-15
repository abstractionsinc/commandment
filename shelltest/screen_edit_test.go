//go:build !windows

package shelltest_test

import (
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

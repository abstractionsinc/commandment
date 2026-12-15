//go:build !windows

package shelltest_test

import "testing"

func TestCompletionBoundaryWithIncompletePresentation(t *testing.T) {
	t.Parallel()
	for _, test := range []struct {
		name, output string
		lines        []string
	}{
		{
			name:   "complete",
			output: "\x1b[2J\x1b[Hheld",
			lines:  []string{"held"},
		},
		{
			name:   "empty",
			output: "\x1b[2J\x1b[H",
			lines:  []string{},
		},
		{
			name:   "osc",
			output: "\x1b]0;unfinished",
		},
		{
			name:   "dcs",
			output: "\x1bPunfinished",
		},
		{
			name:   "csi",
			output: "\x1b[123",
		},
		{
			name:   "utf8",
			output: "\xe2\x82",
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			assertHeldScreen(t, test.output, test.lines)
		})
	}
}

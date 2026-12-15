package conformance

import (
	"context"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// Lifecycle usage failures are rendered by the public diagnostic writer, not
// merely classified as codes. The rendered problem names the exact inactive
// spelling and explains why it is unusable in the active release.
func TestLifecycleDiagnosticRenderingNamesInactiveSpelling(t *testing.T) {
	t.Parallel()
	type config struct {
		Future  bool
		Removed bool
	}
	definition := cli.Definition[config]{
		Name:    "tool",
		Release: cli.Release.SemVer("2.0.0"),
		Help:    cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[config]) {
			future := root.Flags.Bool(&root.Config.Future)
			future.Long("future-flag").Release(cli.ReleaseLifecycle{IntroducedIn: "3.0.0"})
			removed := root.Flags.Bool(&root.Config.Removed)
			removed.Long("removed-flag").Release(cli.ReleaseLifecycle{RemovedIn: "2.0.0"})
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)

	for _, test := range []struct {
		name string
		args []string
		want string
	}{
		{
			name: "not introduced",
			args: []string{"--future-flag"},
			want: `flag --future-flag is not available in this release`,
		},
		{
			name: "removed",
			args: []string{"--removed-flag"},
			want: `flag --removed-flag was removed`,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			runErr := app.Run(t.Context(), cli.RunRequest{Args: test.args})
			if runErr == nil {
				t.Fatal("Run() error = nil, want lifecycle rejection")
			}
			var rendered strings.Builder
			if err := cli.WriteError(&rendered, runErr); err != nil {
				t.Fatalf("WriteError() error = %v", err)
			}
			if !strings.Contains(rendered.String(), test.want) {
				t.Fatalf("WriteError() output = %q, want substring %q", rendered.String(), test.want)
			}
		})
	}
}

package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

// A unique-prefix spelling that matches two child names has no selected
// child owner. The initial dashless flag is independently recognized.
func TestAmbiguousCommandPrefixAndDashlessOwner(t *testing.T) {
	t.Parallel()
	type config struct{ A bool }
	for _, release := range []string{"1", "2"} {
		for _, temporal := range []bool{false, true} {
			calls := 0
			definition := cli.Definition[config]{Name: "tool", Release: cli.Release.Ordered(release, "1", "2"), Help: cli.HelpConfig{Disabled: true}, Declare: func(b *cli.CommandBuilder[config]) {
				b.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
				b.Dialect.CommandMatching(cli.NameMatchingUniquePrefix)
				b.Flags.Bool(&b.Config.A).Short('a').FixedValue(true)
				b.Subcommands.Command(cli.Command[config]{Name: "apple", Run: func(context.Context, *config) error { return nil }})
				life := cli.ReleaseLifecycle{}
				if temporal {
					life.IntroducedIn = "2"
				}
				b.Subcommands.Command(cli.Command[config]{Name: "apricot", Release: life, Run: func(context.Context, *config) error { return nil }})
			}, Run: func(_ context.Context, c *config) error {
				calls++
				if !c.A {
					t.Error("flag value absent")
				}
				return nil
			}}
			app, err := cli.Compile(definition)
			// The non-temporal case has no effective unique child prefix at any release.
			// The temporal case has at least one release where apple uniquely owns a.
			t.Logf("release=%s temporal=%t Compile=%v", release, temporal, err)
			if temporal {
				if err == nil {
					t.Error("temporal overlap accepted")
				}
				continue
			}
			if err != nil {
				t.Errorf("ambiguous prefix cannot select a child: %v", err)
				continue
			}
			err = app.Run(t.Context(), cli.RunRequest{Args: []string{"a"}})
			t.Logf("Run=%v calls=%d", err, calls)
			if err != nil || calls != 1 {
				t.Errorf("accepted grammar fails to deliver flag: %v", err)
			}
		}
	}
}

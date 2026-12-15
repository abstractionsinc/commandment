package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
)

func TestLifecyclePrefixCustody(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		release, token, want string
		flag                 bool
	}{
		{"1", "a", "apple", false},
		{"2", "a", "ambiguous", false},
		{"1", "apricot", "not-introduced", false},
		{"1", "a", "flag", true},
		{"2", "a", "flag", true},
	} {
		t.Run(tc.release+"/"+tc.token+"/"+tc.want, func(t *testing.T) {
			t.Parallel()
			type config struct{ A bool }
			actual := ""
			definition := cli.Definition[config]{Name: "prefix", Help: cli.HelpConfig{Disabled: true}, Release: cli.Release.Ordered(tc.release, "1", "2"), Declare: func(b *cli.CommandBuilder[config]) {
				b.Dialect.CommandMatching(cli.NameMatchingUniquePrefix)
				if tc.flag {
					b.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
					b.Flags.Bool(&b.Config.A).Short('a').FixedValue(true)
				}
				b.Subcommands.Command(cli.Command[config]{Name: "apple", Run: func(context.Context, *config) error { actual = "apple"; return nil }})
				life := cli.ReleaseLifecycle{IntroducedIn: "2"}
				if tc.flag {
					life = cli.ReleaseLifecycle{}
				}
				b.Subcommands.Command(cli.Command[config]{Name: "apricot", Release: life, Run: func(context.Context, *config) error { actual = "apricot"; return nil }})
			}, Run: func(_ context.Context, c *config) error {
				if c.A {
					actual = "flag"
				}
				return nil
			}}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatalf("compile: %v", err)
			}
			err = app.Run(t.Context(), cli.RunRequest{Args: []string{tc.token}})
			if tc.want == "apple" || tc.want == "flag" {
				if err != nil || actual != tc.want {
					t.Errorf("want %s got handler %s error %v diagnostics=%+v", tc.want, actual, err, cli.Diagnostics(err).Diagnostics)
				}
				return
			}
			if err == nil || actual != "" {
				t.Fatalf("expected rejection, got %s %v", actual, err)
			}
			ds := cli.Diagnostics(err).Diagnostics
			t.Logf("rejection diagnostics=%+v", ds)
			if len(ds) == 0 {
				t.Fatal("no diagnostic")
			}
			if tc.want == "ambiguous" && string(ds[0].Code) != "ambiguous-command" {
				t.Errorf("wrong code %s", ds[0].Code)
			}
			if tc.want == "not-introduced" && string(ds[0].Code) != "not-introduced-command" {
				t.Errorf("wrong code %s", ds[0].Code)
			}
		})
	}
}

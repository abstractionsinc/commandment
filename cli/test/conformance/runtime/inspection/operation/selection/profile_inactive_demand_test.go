package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A profile artifact retains declaration identity independently of evaluation
// demand: the unselected branch is absent from the invocation artifact while
// the static Schema still owns its declarations. A retained profile-local value
// on an unselected command has no settled invocation observation and therefore
// remains Unknown rather than acquiring a false resolved/absent outcome.
func TestInspectionProfileRetainsInactiveDeclarationsAndUnknownDemand(t *testing.T) {
	t.Parallel()
	type childConfig struct{ Value string }
	type cfg struct{ Profile string }
	definition := cli.Definition[cfg]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Declare: func(root *cli.CommandBuilder[cfg]) {
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(b *cli.ValueDomainBuilder[string]) {
				b.Value("a", "a")
				b.Value("b", "b")
			})
			selector := root.Values.Value(&root.Config.Profile, domain)
			root.Values.Default(selector, "a")
			root.Flags.ValueFor(selector).Occurrences(cli.Count.Optional()).Long("profile")
			root.Profiles.Switch(selector, func(cases *cli.GrammarProfileCases[cfg, string]) {
				cases.Case("a", func(*cli.CommandBuilder[cfg]) {})
				cases.Case("b", func(caseBuilder *cli.CommandBuilder[cfg]) {
					caseBuilder.Subcommands.Command(cli.Command[childConfig]{
						Name: "deep",
						Declare: func(deep *cli.CommandBuilder[childConfig]) {
							deep.Flags.String(&deep.Config.Value).Long("value")
						},
						Run: func(context.Context, *childConfig) error { return nil },
					})
				})
			})
		},
		Run: func(context.Context, *cfg) error { return nil },
	}
	app := clitest.Compile(t, definition)
	schema := app.Schema()
	unusedSpellings := 0
	for _, spelling := range schema.FlagSpellings {
		if spelling.Spelling.Text == "--value" {
			unusedSpellings++
		}
	}
	if unusedSpellings != 1 {
		t.Fatalf("static Schema retains %d --value spellings, want 1", unusedSpellings)
	}

	for _, test := range []struct {
		name      string
		args      []string
		wantChild bool
		wantState cli.ResolutionState
	}{
		{name: "inactive branch", args: nil},
		{name: "active unselected", args: []string{"--profile", "b"}, wantChild: true, wantState: cli.ResolutionStateUnknown},
		{name: "active selected", args: []string{"--profile", "b", "deep", "--value", "kept"}, wantChild: true, wantState: cli.ResolutionStateResolved},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: test.args})
			if err != nil {
				t.Fatalf("Inspect() error = %v", err)
			}
			root := got.Commands[got.Selection.Command.Root]
			if root.Profile == 0 {
				t.Fatal("selected profile lost its nonzero profile identity")
			}
			var spellingID cli.FlagSpellingID
			for id, spelling := range got.FlagSpellings {
				if spelling.Spelling.Text == "--value" {
					spellingID = id
				}
			}
			if !test.wantChild {
				if spellingID != 0 {
					t.Fatalf("inactive profile declaration leaked into invocation artifact: %+v", got.FlagSpellings[spellingID])
				}
				for _, command := range got.Commands {
					if command.Name == "deep" {
						t.Fatal("inactive profile command leaked into invocation artifact")
					}
				}
				return
			}
			if spellingID == 0 {
				t.Fatal("active profile spelling missing")
			}
			flag, ok := got.Flags[got.FlagSpellings[spellingID].Flag]
			if !ok || !flag.Available || flag.Present != (test.wantState == cli.ResolutionStateResolved) {
				t.Fatalf("flag = %+v, want available present=%t", flag, test.wantState == cli.ResolutionStateResolved)
			}
			value, ok := got.Values[flag.Destination]
			if !ok || value.State != test.wantState {
				t.Fatalf("value = %+v, want state %v", value, test.wantState)
			}
			if test.wantState == cli.ResolutionStateUnknown && len(value.Contributors) != 0 {
				t.Fatalf("unknown value claims contributors: %+v", value)
			}
			if test.wantState == cli.ResolutionStateResolved {
				if value.Representation == nil || len(value.Contributors) == 0 {
					t.Fatalf("resolved value has no settled representation/contributors: %+v", value)
				}
			}
		})
	}
}

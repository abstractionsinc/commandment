package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestProfileSuppressionLocator(t *testing.T) {
	t.Parallel()
	type config struct{ Profile string }
	testDefinition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{Disabled: true},
		Run:  func(context.Context, *config) error { return nil },
		Declare: func(root *cli.CommandBuilder[config]) {
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(b *cli.ValueDomainBuilder[string]) {
				b.Value("a", "a")
				b.Value("b", "b")
			})
			profile := root.Values.Value(&root.Config.Profile, domain)
			root.Values.Default(profile, "b")
			root.Flags.ValueFor(profile).Occurrences(cli.Count.Optional()).Long("profile")
			root.Advisory.Always(cli.Advisory{Code: "ready", Severity: cli.NoticeSeverityWarning, Message: "ready"})
			root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
				cases.Case("a", func(active *cli.CommandBuilder[config]) {
					active.Notice.SuppressWhen(active.When.Resolved(profile), cli.NoticeMatch{AdvisoryCode: "ready"})
				})
				cases.Case("b", func(active *cli.CommandBuilder[config]) {
					active.Notice.SuppressWhen(active.When.Resolved(profile), cli.NoticeMatch{AdvisoryCode: "ready"})
				})
			})
		},
	}
	app := clitest.Compile(t, testDefinition)
	for index, profile := range []string{"a", "b"} {
		t.Run(profile, func(t *testing.T) {
			t.Parallel()
			in, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"--profile", profile}})
			if err != nil {
				t.Fatal("inspect:", err)
			}
			if len(in.Notices) != 1 || len(in.Notices[0].SuppressedBy) != 1 {
				t.Fatal("expected one suppression locator")
			}
			loc := in.Notices[0].SuppressedBy[0]
			command := in.Commands[loc.Command]
			if loc.Command != in.Selection.Command.Root || loc.Index != index || len(command.NoticeSuppressions) != 2 {
				t.Fatalf("suppression locator=%+v, collection=%+v, want stable index %d", loc, command.NoticeSuppressions, index)
			}
			if command.NoticeSuppressions[loc.Index].Profile != command.Profile {
				t.Fatal("locator does not identify the active profile's suppression")
			}
		})
	}
}

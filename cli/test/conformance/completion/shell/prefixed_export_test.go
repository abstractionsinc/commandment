package conformance

import (
	"bytes"
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestShellExportPrefixedRouteAndDiagnosticAnchor(t *testing.T) { //nolint:tparallel // Subtests share mutable capture/counter state; parallel execution would race.
	t.Parallel()
	type config struct{ Gate, Extra, Profile, Local string }
	var computed, provided, ran int
	testDefinition := cli.Definition[config]{
		Name: "tool", ShellCompletion: cli.ShellCompletion{Shells: []cli.ShellCompletionProvider{cli.Shell.Fish}},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Dialect.ResponseFiles(true)
			gate := root.Values.String(&root.Config.Gate)
			root.Values.ComputedDefault(gate, cli.Value.ComputedBy(func(context.Context, *config, cli.Dependencies) (string, error) { computed++; return "open", nil }))
			root.AvailableWhen(root.When.Equal(gate, "open"))
			root.Flags.String(&root.Config.Extra).Long("extra")
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(b *cli.ValueDomainBuilder[string]) { b.Value("a", "a"); b.Value("b", "b") })
			profile := root.Values.Value(&root.Config.Profile, domain)
			root.Values.Default(profile, "b")
			root.Flags.ValueFor(profile).Occurrences(cli.Count.Optional()).Long("profile")
			root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
				cases.Case("a", func(*cli.CommandBuilder[config]) {})
				cases.Case("b", func(active *cli.CommandBuilder[config]) { active.Flags.String(&active.Config.Local).Long("local") })
			})
			root.Subcommands.CommandsFrom(func(_ context.Context, _ *cli.CommandBatch[config]) error { provided++; return nil })
		},
		Run: func(_ context.Context, c *config) error {
			ran++
			if c.Extra != "completion" {
				t.Errorf("ordinary flag value=%q", c.Extra)
			}
			return nil
		},
	}
	app := clitest.Compile(t, testDefinition)
	want, err := app.ShellCompletionScript(cli.Shell.Fish)
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name     string
		args     []string
		response string
		invalid  bool
	}{
		{name: "direct", args: []string{"completion", "fish"}},
		{name: "prefix", args: []string{"--extra", "v", "completion", "fish"}},
		{name: "assigned", args: []string{"--extra=v", "completion", "fish"}},
		{name: "profile prefix", args: []string{"--profile", "b", "--local", "v", "completion", "fish"}},
		{name: "profile default", args: []string{"--local", "v", "completion", "fish"}},
		{name: "response", args: []string{"@export"}, response: "--extra v completion fish"},
		{name: "profile response", args: []string{"@export"}, response: "--profile b --local v completion fish"},
		{name: "invalid", args: []string{"completion", "not-a-shell"}, invalid: true},
		{name: "prefixed invalid", args: []string{"--extra", "v", "completion", "not-a-shell"}, invalid: true},
	}
	for _, test := range tests { //nolint:paralleltest // Subtests share mutable capture/counter state; parallel execution would race.
		t.Run(test.name, func(t *testing.T) {
			var out bytes.Buffer
			request := cli.RunRequest{Args: test.args, Stdout: &out, ResponseFiles: cli.ResponseFileAccess{Load: func(context.Context, cli.ResponseFileRequest) (cli.ResponseFile, error) {
				return cli.ResponseFile{Key: "export", Content: []byte(test.response)}, nil
			}}}
			err := app.Run(t.Context(), request)
			if computed != 0 || provided != 0 || ran != 0 {
				t.Fatalf("ordinary effects: computed=%d provided=%d ran=%d", computed, provided, ran)
			}
			if !test.invalid {
				if err != nil || out.String() != want {
					t.Fatalf("export err=%v exact output=%t", err, out.String() == want)
				}
				return
			}
			diagnostics := cli.Diagnostics(err).Diagnostics
			if err == nil || out.Len() != 0 || len(diagnostics) != 1 {
				t.Fatalf("invalid export: err=%v output bytes=%d diagnostics=%v", err, out.Len(), diagnostics)
			}
			d := diagnostics[0]
			if d.Code != cli.DiagnosticInvalidValue || d.Command == 0 || d.Declaration.ArgumentTerm == 0 || d.Subject != "<shell>" || len(d.CommandPath) != 1 || d.CommandPath[0] != "completion" || d.Span == nil || len(d.Origins) == 0 {
				t.Fatalf("invalid shell anchor=%+v", d)
			}
		})
	}
	if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"--extra", "completion"}}); err != nil || computed != 1 || ran != 1 {
		t.Fatalf("ordinary route: err=%v computed=%d ran=%d", err, computed, ran)
	}
}

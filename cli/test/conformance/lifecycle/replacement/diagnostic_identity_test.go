package conformance

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestLifecycleDiagnosticReplacementIdentity(t *testing.T) {
	t.Parallel()
	type config struct{ Mode, Text string }
	removed := cli.ReleaseLifecycle{DeprecatedIn: "1.0.0", RemovedIn: "2.0.0"}
	definition := cli.Definition[config]{
		Name: "proof", Release: cli.Release.SemVer("2.0.0"),
		Help:            cli.HelpConfig{Disabled: true},
		ShellCompletion: cli.ShellCompletion{Disabled: true},
		Declare: func(b *cli.CommandBuilder[config]) {
			flag := b.Flags.String(&b.Config.Text)
			old := flag.Long("old").Release(removed)
			current := flag.Long("new")
			old.ReplacedBy(current)
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(d *cli.ValueDomainBuilder[string]) {
				current := d.Value("current", "typed-current")
				old := d.Alias("legacy", current).Release(removed)
				old.ReplacedBy(current)
			})
			b.Flags.Value(&b.Config.Mode, domain).Long("mode")
			oldCommand := b.Subcommands.Command(cli.Command[config]{Name: "old-command", Release: removed})
			newCommand := b.Subcommands.Command(cli.Command[config]{Name: "new-command"})
			oldCommand.ReplacedBy(newCommand)
		}, Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	root := clitest.RootCommand()
	domain := root.Flag("--mode").Value().Domain(cli.ValueDomainUseDestination)
	// The catalog is independent evidence that the replacement relation exists.
	schema.Require(t, root.Flag("--new").Spelling("--old").ReplacedBy(root.Flag("--new").Spelling("--new")), domain.Entry("legacy").ReplacedBy(domain.Entry("current")), root.Command("old-command").CanonicalEntry().ReplacedBy(root.Command("new-command").CanonicalEntry()))
	for _, tc := range []struct {
		name         string
		args         []string
		code         cli.DiagnosticCode
		kind         cli.DeclarationKind
		presentation string
	}{
		{"spelling", []string{"--old=x"}, cli.DiagnosticRemovedFlag, cli.DeclarationKindFlagSpelling, "--new"},
		{"domain", []string{"--mode=legacy"}, cli.DiagnosticRemovedValue, cli.DeclarationKindValueDomainEntry, "current"},
		{"command", []string{"old-command"}, cli.DiagnosticRemovedCommand, cli.DeclarationKindCommandEntry, "new-command"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			check := func(ds []cli.Diagnostic) {
				t.Helper()
				count := 0
				for _, d := range ds {
					if d.Code != tc.code {
						continue
					}
					count++
					if d.Declaration.Kind != tc.kind || d.Replacement == nil || d.Replacement.Target.Kind != tc.kind || d.Replacement.Target == d.Declaration || d.Replacement.Presentation != tc.presentation {
						t.Errorf("incorrect migration diagnostic: %+v replacement=%+v", d, d.Replacement)
					}
				}
				if count != 1 {
					t.Errorf("diagnostics=%+v", ds)
				}
			}
			result, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: tc.args})
			if err == nil {
				t.Fatal("removed input accepted")
			}
			check(result.Diagnostics)
			check(cli.Diagnostics(err).Diagnostics)
			err = app.Run(t.Context(), cli.RunRequest{Args: tc.args})
			if err == nil {
				t.Fatal("removed input executed")
			}
			check(cli.Diagnostics(err).Diagnostics)
		})
	}
}

func TestGrammarDiagnosticSingularIdentity(t *testing.T) {
	t.Parallel()
	type config struct{ Value, Gate string }
	for _, tc := range []struct {
		name    string
		args    []string
		code    cli.DiagnosticCode
		kind    cli.DeclarationKind
		declare func(*cli.CommandBuilder[config])
	}{
		{"missing-flag", nil, cli.DiagnosticRepeatedFlag, cli.DeclarationKindFlag, func(b *cli.CommandBuilder[config]) {
			b.Flags.String(&b.Config.Value).Occurrences(cli.Count.Exactly(1)).Long("value")
		}},
		{"repeated-flag", []string{"--value=a", "--value=b"}, cli.DiagnosticRepeatedFlag, cli.DeclarationKindFlagSpelling, func(b *cli.CommandBuilder[config]) {
			b.Flags.String(&b.Config.Value).Occurrences(cli.Count.Exactly(1)).Long("value")
		}},
		{"blocked-default", nil, cli.DiagnosticBlockedCommandDefault, cli.DeclarationKindUnknown, func(b *cli.CommandBuilder[config]) {
			gate := b.Values.String(&b.Config.Gate)
			b.Flags.ValueFor(gate).Long("gate")
			b.Subcommands.Command(cli.Command[config]{Name: "child"}).Default().AvailableWhen(b.When.Resolved(gate))
		}},
		{"unknown-flag", []string{"--unknown"}, cli.DiagnosticUnknownFlag, cli.DeclarationKindUnknown, func(b *cli.CommandBuilder[config]) { b.Flags.String(&b.Config.Value).Long("value") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			definition := cli.Definition[config]{Name: "proof", Help: cli.HelpConfig{Disabled: true}, ShellCompletion: cli.ShellCompletion{Disabled: true}, Declare: tc.declare, Run: func(context.Context, *config) error { return nil }}
			app := clitest.Compile(t, definition)
			result, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: tc.args})
			if err == nil {
				t.Fatal("invalid input accepted")
			}
			for _, ds := range [][]cli.Diagnostic{result.Diagnostics, cli.Diagnostics(err).Diagnostics} {
				count := 0
				for _, d := range ds {
					if d.Code != tc.code {
						continue
					}
					count++
					if d.Declaration.Kind != tc.kind {
						t.Errorf("diagnostic=%+v want kind=%v", d, tc.kind)
					}
					switch tc.kind {
					case cli.DeclarationKindFlag:
						if d.Declaration.Flag == 0 {
							t.Error("flag identity absent")
						}
					case cli.DeclarationKindFlagSpelling:
						if d.Declaration.FlagSpelling == 0 {
							t.Error("spelling identity absent")
						}
					}
					if tc.name == "blocked-default" && (d.Default == 0 || len(result.CommandDefaults) != 1) {
						t.Errorf("default identity missing: %+v", d)
					}
					if tc.name == "unknown-flag" && (d.Default != 0 || d.Replacement != nil) {
						t.Errorf("invented identity: %+v", d)
					}
				}
				if count != 1 {
					t.Errorf("diagnostics=%+v want %v", ds, tc.code)
				}
			}
		})
	}
}

func TestRemovedLiteralDiagnosticReplacementIdentity(t *testing.T) {
	t.Parallel()
	removed := cli.ReleaseLifecycle{DeprecatedIn: "1.0.0", RemovedIn: "2.0.0"}
	definition := cli.Definition[struct{}]{Name: "proof", Release: cli.Release.SemVer("2.0.0"), Help: cli.HelpConfig{Disabled: true}, ShellCompletion: cli.ShellCompletion{Disabled: true}, Declare: func(b *cli.CommandBuilder[struct{}]) {
		b.Arguments.Form(func(f *cli.ArgumentFormBuilder[struct{}]) {
			old := f.Literal("old").Release(removed)
			current := f.Literal("new")
			old.ReplacedBy(current)
		})
	}, Run: func(context.Context, *struct{}) error { return nil }}
	app := clitest.Compile(t, definition)
	result, err := app.Inspect(t.Context(), cli.InspectionRequest{Args: []string{"old", "new"}})
	if err == nil {
		t.Fatal("removed literal accepted")
	}
	for _, ds := range [][]cli.Diagnostic{result.Diagnostics, cli.Diagnostics(err).Diagnostics} {
		if len(ds) != 1 || ds[0].Code != cli.DiagnosticRemovedArgument || ds[0].Declaration.Kind != cli.DeclarationKindArgumentTerm || ds[0].Replacement == nil || ds[0].Replacement.Target.Kind != cli.DeclarationKindArgumentTerm || ds[0].Replacement.Presentation != "new" {
			t.Errorf("diagnostics=%+v", ds)
		}
	}
}

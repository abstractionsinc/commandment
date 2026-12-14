package clitest_test

import (
	"context"
	"errors"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestDiagnosticCommandEntrySubjectIdentity(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name:    "tool",
		Release: cli.Release.SemVer("2.0.0"),
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			command := cli.Command[struct{}]{
				Name: "old",
				Release: cli.ReleaseLifecycle{
					RemovedIn: "2.0.0",
				},
			}
			root.Subcommands.Command(command)
		},
	}
	app := clitest.Compile(t, definition)
	schema := app.Schema()
	entries := schema.Commands[schema.Root].CommandEntries
	if len(entries) != 1 || entries[0] == 0 {
		t.Fatal("invalid command-entry premise")
	}
	id := entries[0]
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"old"},
	}
	proof := clitest.Inspect(ctx, app, request)
	observed, err := proof.Inspection()
	if err == nil {
		t.Fatal("expected rejected nontruncated inspection (check 1): err is nil, want non-nil")
	}
	if observed.Truncated {
		t.Fatal("expected rejected nontruncated inspection (check 2): observed.Truncated = true, want false")
	}

	for _, ds := range [][]cli.Diagnostic{observed.Diagnostics, cli.Diagnostics(err).Diagnostics} {
		if len(ds) != 1 {
			t.Fatalf("invalid removed-entry premise (check 1): len(ds) = %d, want %d", len(ds), 1)
		}
		if ds[0].Code != cli.DiagnosticRemovedCommand {
			t.Fatalf("invalid removed-entry premise (check 2): ds[0].Code = %v, want %v", ds[0].Code, cli.DiagnosticRemovedCommand)
		}
		if ds[0].Declaration != (cli.DeclarationIdentity{
			Kind:         cli.DeclarationKindCommandEntry,
			CommandEntry: id,
		}) {
			t.Fatal("invalid removed-entry premise (check 3): ds[0].Declaration != (cli.DeclarationIdentity{    Kind:         cli.DeclarationKindCommandEntry,    CommandEntry: id,   }) = true, want false")
		}
	}
	diagnostic := clitest.Diagnostic(cli.DiagnosticRemovedCommand)
	exact := diagnostic.On(clitest.CommandEntryByID(id))
	foreign := diagnostic.On(clitest.CommandEntryByID(id + 1000))
	proof.Require(t, clitest.FailsWith(exact.Present()), foreign.Absent(), clitest.DiagnosticsExactly(exact))
	diagnostics := clitest.Diagnostics(err)
	diagnostics.Require(t, exact.Present(), foreign.Absent(), clitest.DiagnosticsExactly(exact))
}

func TestDiagnosticArgumentFormSubjectIdentity(t *testing.T) {
	t.Parallel()
	type configuration struct{ Text string }
	cause := errors.New("form parser failure")
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			value := root.Values.String(&root.Config.Text)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[configuration]) {
				parse := func(context.Context, []string) (string, error) { return "", cause }
				format := func(text string) []string { return []string{text} }
				language := cli.TokenLanguage[string]{
					Name:   "text",
					Count:  cli.Count.Exactly(1),
					Parse:  parse,
					Format: format,
				}
				form.Tokens(value, "text", language)
			})
		},
	}
	app := clitest.Compile(t, definition)
	schema := app.Schema()
	forms := schema.Commands[schema.Root].ArgumentForms
	if len(forms) != 1 || forms[0] == 0 {
		t.Fatal("invalid authored argument-form premise")
	}
	id := forms[0]
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"text"},
	}
	proof := clitest.Inspect(ctx, app, request)
	observed, err := proof.Inspection()
	if !errors.Is(err, cause) {
		t.Fatal("expected nontruncated original parser failure, got (check 1): !errors.Is(err, cause) = true, want false")
	}
	if observed.Truncated {
		t.Fatal("expected nontruncated original parser failure, got (check 2): observed.Truncated = true, want false")
	}

	for _, ds := range [][]cli.Diagnostic{observed.Diagnostics, cli.Diagnostics(err).Diagnostics} {
		if len(ds) != 1 {
			t.Fatalf("invalid failed-form premise (check 1): len(ds) = %d, want %d", len(ds), 1)
		}
		if ds[0].Code != cli.DiagnosticInputParserFailure {
			t.Fatalf("invalid failed-form premise (check 2): ds[0].Code = %v, want %v", ds[0].Code, cli.DiagnosticInputParserFailure)
		}
		if ds[0].Declaration != (cli.DeclarationIdentity{
			Kind:         cli.DeclarationKindArgumentForm,
			ArgumentForm: id,
		}) {
			t.Fatal("invalid failed-form premise (check 3): ds[0].Declaration != (cli.DeclarationIdentity{    Kind:         cli.DeclarationKindArgumentForm,    ArgumentForm: id,   }) = true, want false")
		}
	}
	diagnostic := clitest.Diagnostic(cli.DiagnosticInputParserFailure)
	exact := diagnostic.On(clitest.ArgumentFormByID(id))
	foreign := diagnostic.On(clitest.ArgumentFormByID(id + 1000))
	expectations := []clitest.InspectionExpectation{
		clitest.FailsWith(exact.Present()),
		diagnostic.On(clitest.RootCommand().ArgumentFormAt(0)).Present(),
		foreign.Absent(),
		clitest.DiagnosticsExactly(exact),
	}
	proof.Require(t, expectations...)
	diagnostics := clitest.Diagnostics(err)
	diagnostics.Require(t, exact.Present(), foreign.Absent(), clitest.DiagnosticsExactly(exact))
}

func TestDiagnosticDefaultSubjectIdentity(t *testing.T) {
	t.Parallel()
	type configuration struct{ Gate string }
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			gate := root.Values.String(&root.Config.Gate)
			root.Flags.ValueFor(gate).Long("gate")
			root.Subcommands.Command(cli.Command[configuration]{
				Name: "child",
			}).Default().AvailableWhen(root.When.Resolved(gate))
		},
	}
	app := clitest.Compile(t, definition)
	schema := app.Schema()
	defaults := schema.Commands[schema.Root].CommandDefaults
	if len(defaults) != 1 || defaults[0] == 0 {
		t.Fatal("invalid authored default premise")
	}
	id := defaults[0]
	ctx := t.Context()
	proof := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	observed, err := proof.Inspection()
	if err == nil {
		t.Fatal("expected rejected nontruncated inspection (check 1): err is nil, want non-nil")
	}
	if observed.Truncated {
		t.Fatal("expected rejected nontruncated inspection (check 2): observed.Truncated = true, want false")
	}

	for _, ds := range [][]cli.Diagnostic{observed.Diagnostics, cli.Diagnostics(err).Diagnostics} {
		if len(ds) != 1 {
			t.Fatalf("invalid blocked-default premise (check 1): len(ds) = %d, want %d", len(ds), 1)
		}
		if ds[0].Code != cli.DiagnosticBlockedCommandDefault {
			t.Fatalf("invalid blocked-default premise (check 2): ds[0].Code = %v, want %v", ds[0].Code, cli.DiagnosticBlockedCommandDefault)
		}
		if ds[0].Default != id {
			t.Fatal("invalid blocked-default premise (check 3): ds[0].Default != id = true, want false")
		}
		if ds[0].Command != schema.Root {
			t.Fatal("invalid blocked-default premise (check 4): ds[0].Command != schema.Root = true, want false")
		}
	}
	diagnostic := clitest.Diagnostic(cli.DiagnosticBlockedCommandDefault)
	exact := diagnostic.On(clitest.CommandDefaultByID(id))
	relative := diagnostic.On(clitest.RootCommand().DefaultAt(0))
	foreign := diagnostic.On(clitest.CommandDefaultByID(id + 1000))
	expectations := []clitest.InspectionExpectation{
		clitest.FailsWith(exact.Present()),
		relative.Present(),
		foreign.Absent(),
		clitest.DiagnosticsExactly(exact),
	}
	proof.Require(t, expectations...)
	diagnostics := clitest.Diagnostics(err)
	diagnostics.Require(t, exact.Present(), foreign.Absent(), clitest.DiagnosticsExactly(exact))
}

package clitest_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// A closed root does not establish absence under an unresolved child.
// Materializing the child can close its namespace or retain a partial namespace.
func TestNestedCommandNamespaceAuthority(t *testing.T) {
	t.Parallel()
	type config struct{}
	failure := errors.New("serve command provider failed")
	root := clitest.RootCommand()
	serve, other := root.Command("serve"), root.Command("other")
	known := serve.Command("known")
	missing := serve.Command("missing")
	run := func(context.Context, *config) error { panic("inspection ran handler") }
	for _, state := range []string{"unresolved", "incomplete", "complete"} {
		definition := cli.Definition[config]{
			Name: "tool",
			Help: cli.HelpConfig{
				Disabled: true,
			},
			ShellCompletion: cli.ShellCompletion{
				Disabled: true,
			},
			Declare: func(b *cli.CommandBuilder[config]) {
				command := cli.Command[config]{
					Name: "serve",
					Declare: func(child *cli.CommandBuilder[config]) {
						command := cli.Command[config]{
							Name: "known",
							Run:  run,
						}
						child.Subcommands.Command(command)
						provideCommands := func(context.Context, *cli.CommandBatch[config]) error {
							if state == "unresolved" {
								panic("unselected provider called")
							}
							if state == "incomplete" {
								return failure
							}
							return nil
						}
						child.Subcommands.CommandsFrom(provideCommands)
					},
				}
				b.Subcommands.Command(command)
				otherCommand := cli.Command[config]{
					Name:       "other",
					Run:        run,
					Middleware: []cli.Middleware[config]{func(context.Context, *config, cli.MiddlewareNext) error { panic("inspection ran middleware") }},
				}
				b.Subcommands.Command(otherCommand)
			},
		}
		app := clitest.Compile(t, definition)
		request := cli.InspectionRequest{
			Args: []string{"serve", "known"},
		}
		if state == "unresolved" {
			request.Args = []string{"other"}
		}
		ctx := t.Context()
		proof := clitest.Inspect(ctx, app, request)
		observed, err := proof.Inspection()
		rootRecord := observed.Commands[observed.Selection.Command.Root]
		var serveRecord cli.CommandInspection
		for _, record := range observed.Commands {
			if slices.Equal(record.Path, []string{"serve"}) {
				serveRecord = record
			}
		}
		want := cli.CommandNamespaceComplete
		var prefix []clitest.InspectionExpectation
		switch state {
		case "unresolved":
			want = cli.CommandNamespaceUnresolved
		case "incomplete":
			want = cli.CommandNamespaceIncomplete
			prefix = []clitest.InspectionExpectation{clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticCommandProviderFailure).Present())}
		}
		if observed.Truncated || rootRecord.NamespaceCompleteness != cli.CommandNamespaceComplete || serveRecord.ID == 0 || serveRecord.NamespaceCompleteness != want || (state == "incomplete" && !errors.Is(err, failure)) || (state != "incomplete" && err != nil) {
			t.Fatalf("invalid %s namespace premise: root=%v serve=%v truncated=%v err=%v", state, rootRecord.NamespaceCompleteness, serveRecord.NamespaceCompleteness, observed.Truncated, err)
		}
		prove := func(expectations ...clitest.InspectionExpectation) {
			t.Helper()
			clonedPrefix := slices.Clone(prefix)
			proof.Require(t, append(clonedPrefix, expectations...)...)
		}
		prove(root.NamespaceCompleteness(cli.CommandNamespaceComplete), serve.NamespaceCompleteness(want), serve.Exists(), other.Exists(), known.Exists(), root.ChildrenExactly(serve, other))
		if state == "complete" {
			prove(missing.DoesNotExist(), clitest.Command("serve", "missing").DoesNotExist(), clitest.CommandByID(999999).DefaultAt(0).DoesNotExist(), serve.ChildrenExactly(known), serve.ProviderAt(0).NoLocalization(), serve.ProviderAt(0).EntriesExactly())
		}
		if state == "unresolved" {
			if observed.ExecutionAdmission.Status != cli.ExecutionAdmissionReady {
				t.Fatalf("invalid execution premise (check 1): observed.ExecutionAdmission.Status = %v, want %v", observed.ExecutionAdmission.Status, cli.ExecutionAdmissionReady)
			}
			if len(observed.ExecutionAdmission.Middleware) != 1 {
				t.Fatalf("invalid execution premise (check 2): len(observed.ExecutionAdmission.Middleware) = %d, want %d", len(observed.ExecutionAdmission.Middleware), 1)
			}
			if len(observed.Tokens) != 1 {
				t.Fatal("invalid execution premise (check 3): len(observed.Tokens) != 1 = true, want false")
			}
		}
	}
}

// The expected identity must belong to the command whose selection is proved.
func TestCommandSelectionRetainsOwnedCoordinates(t *testing.T) {
	t.Parallel()
	type config struct{}
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(b *cli.CommandBuilder[config]) {
			for _, name := range []string{"first", "second"} {
				command := cli.Command[config]{
					Name: name,
					Declare: func(branch *cli.CommandBuilder[config]) {
						command := cli.Command[config]{
							Name: "leaf",
							Declare: func(leaf *cli.CommandBuilder[config]) {
								leaf.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) { form.Literal("fixed") })
							},
						}
						branch.Subcommands.Command(command).Default()
					},
				}
				b.Subcommands.Command(command)
			}
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"first", "fixed"},
	}
	proof := clitest.Inspect(ctx, app, request)
	observed, err := proof.Inspection()
	if err != nil {
		t.Fatal("invalid selection premise (check 1): err is non-nil, want nil")
	}
	if observed.Truncated {
		t.Fatal("invalid selection premise (check 2): observed.Truncated = true, want false")
	}

	var first, second, firstLeaf, secondLeaf cli.CommandInspection
	for _, record := range observed.Commands {
		switch {
		case slices.Equal(record.Path, []string{"first"}):
			first = record
		case slices.Equal(record.Path, []string{"second"}):
			second = record
		case slices.Equal(record.Path, []string{"first", "leaf"}):
			firstLeaf = record
		case slices.Equal(record.Path, []string{"second", "leaf"}):
			secondLeaf = record
		}
	}
	if len(first.CommandDefaults) != 1 {
		t.Fatalf("invalid owned selection premise: defaults (check 1): len(first.CommandDefaults) = %d, want %d", len(first.CommandDefaults), 1)
	}
	if len(second.CommandDefaults) != 1 {
		t.Fatalf("invalid owned selection premise: defaults (check 2): len(second.CommandDefaults) = %d, want %d", len(second.CommandDefaults), 1)
	}
	if len(firstLeaf.ArgumentForms) != 1 {
		t.Fatalf("invalid owned selection premise: defaults (check 3): len(firstLeaf.ArgumentForms) = %d, want %d", len(firstLeaf.ArgumentForms), 1)
	}
	if len(secondLeaf.ArgumentForms) != 1 {
		t.Fatalf("invalid owned selection premise: defaults (check 4): len(secondLeaf.ArgumentForms) = %d, want %d", len(secondLeaf.ArgumentForms), 1)
	}
	if !slices.Equal(first.DefaultSelection.Candidates, first.CommandDefaults) {
		t.Fatal("invalid owned selection premise: defaults (check 5): !slices.Equal(first.DefaultSelection.Candidates, first.CommandDefaults) = true, want false")
	}
	if !slices.Equal(firstLeaf.ArgumentFormSelection.Matches, firstLeaf.ArgumentForms) {
		t.Fatal("invalid owned selection premise: defaults (check 6): !slices.Equal(firstLeaf.ArgumentFormSelection.Matches, firstLeaf.ArgumentForms) = true, want false")
	}

	one := clitest.Command("first")
	leaf := one.Command("leaf")
	expectations := []clitest.InspectionExpectation{
		one.DefaultCandidatesExactly(one.DefaultAt(0)),
		one.DefaultCandidatesExactly(clitest.CommandDefaultByID(first.CommandDefaults[0])),
		leaf.MatchingArgumentFormsExactly(leaf.ArgumentFormAt(0)),
		leaf.MatchingArgumentFormsExactly(clitest.ArgumentFormByID(firstLeaf.ArgumentForms[0])),
	}
	proof.Require(t, expectations...)
}

package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestDiagnosticReplacementIdentity(t *testing.T) {
	t.Parallel()
	type configuration struct{ Text string }
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name:    "tool",
		Release: cli.Release.SemVer("2.0.0"),
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			flag := root.Flags.String(&root.Config.Text)
			old := flag.Long("old").Release(cli.ReleaseLifecycle{
				DeprecatedIn: "1.0.0",
				RemovedIn:    "2.0.0",
			})
			current := flag.Long("new")
			old.ReplacedBy(current)
		},
	}
	app := clitest.Compile(t, definition)
	schema := app.Schema()
	var old, current cli.FlagSpellingID
	for id, spelling := range schema.FlagSpellings {
		switch spelling.Spelling.Text {
		case "--old":
			old = id
		case "--new":
			current = id
		}
	}
	if old == 0 || current == 0 || old == current {
		t.Fatal("invalid replacement declaration premise")
	}
	want := cli.DeclarationIdentity{
		Kind:         cli.DeclarationKindFlagSpelling,
		FlagSpelling: current,
	}
	if replacement := schema.FlagSpellings[old].Replacement; replacement == nil || replacement.Target != want {
		t.Fatal("invalid catalog replacement premise")
	}
	diagnostic := clitest.Diagnostic(cli.DiagnosticRemovedFlag)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--old=x"},
	}
	proof := clitest.Inspect(ctx, app, request)
	i, err := proof.Inspection()
	if err == nil {
		t.Fatal("expected rejected nontruncated inspection (check 1): err is nil, want non-nil")
	}
	if i.Truncated {
		t.Fatal("expected rejected nontruncated inspection (check 2): i.Truncated = true, want false")
	}

	check := func(ds []cli.Diagnostic) {
		t.Helper()
		if len(ds) != 1 {
			t.Fatalf("invalid diagnostic replacement premise: len(ds) = %d, want %d", len(ds), 1)
		}
		if ds[0].Code != cli.DiagnosticRemovedFlag {
			t.Fatalf("invalid diagnostic replacement premise: ds[0].Code = %v, want %v", ds[0].Code, cli.DiagnosticRemovedFlag)
		}
		if ds[0].Declaration != (cli.DeclarationIdentity{
			Kind:         cli.DeclarationKindFlagSpelling,
			FlagSpelling: old,
		}) {
			t.Fatal("invalid diagnostic replacement premise: ds[0].Declaration != (cli.DeclarationIdentity{    Kind:         cli.DeclarationKindFlagSpelling,    FlagSpelling: old,   }) = true, want false")
		}
		if ds[0].Replacement == nil || ds[0].Replacement.Target != want {
			t.Fatal("invalid diagnostic replacement premise: ds[0].Replacement == nil || ds[0].Replacement.Target != want = true, want false")
		}
	}
	check(i.Diagnostics)
	check(cli.Diagnostics(err).Diagnostics)
	proof.Require(t, clitest.FailsWith(diagnostic.Present()), diagnostic.ReplacedBy(clitest.FlagSpellingByID(current)))
	detached := clitest.Diagnostics(err)
	detached.Require(t, diagnostic.ReplacedBy(clitest.FlagSpellingByID(current)))
}

func TestProtectedDiagnosticReplacementIdentity(t *testing.T) {
	t.Parallel()
	type configuration struct{ Text string }
	run := func(context.Context, *configuration) error { return nil }
	definition := cli.Definition[configuration]{
		Name:    "tool",
		Release: cli.Release.SemVer("2.0.0"),
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[configuration]) {
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(d *cli.ValueDomainBuilder[string]) {
				current := d.Value("current", "typed-current")
				old := d.Alias("private-migration-old", current).Release(cli.ReleaseLifecycle{
					DeprecatedIn: "1.0.0",
					RemovedIn:    "2.0.0",
				})
				old.ReplacedBy(current)
			})
			root.Flags.ValueFor(root.Values.Value(&root.Config.Text, domain).Sensitive()).Long("mode")
		},
	}
	app := clitest.Compile(t, definition)
	schema := app.Schema()
	var old, current cli.ValueDomainEntryID
	for id, entry := range schema.ValueDomainEntries {
		switch entry.Name {
		case "private-migration-old":
			old = id
		case "current":
			current = id
		}
	}
	if old == 0 || current == 0 || old == current {
		t.Fatal("invalid replacement declaration premise")
	}
	want := cli.DeclarationIdentity{
		Kind:             cli.DeclarationKindValueDomainEntry,
		ValueDomainEntry: current,
	}
	if replacement := schema.ValueDomainEntries[old].Replacement; replacement == nil || replacement.Target != want {
		t.Fatal("invalid catalog replacement premise")
	}
	diagnostic := clitest.Diagnostic(cli.DiagnosticRemovedValue)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--mode=private-migration-old"},
	}
	proof := clitest.Inspect(ctx, app, request)
	i, err := proof.Inspection()
	if err == nil {
		t.Fatal("expected rejected nontruncated inspection (check 1): err is nil, want non-nil")
	}
	if i.Truncated {
		t.Fatal("expected rejected nontruncated inspection (check 2): i.Truncated = true, want false")
	}

	check := func(ds []cli.Diagnostic) {
		t.Helper()
		if len(ds) != 1 {
			t.Fatalf("invalid diagnostic replacement premise: len(ds) = %d, want %d", len(ds), 1)
		}
		if ds[0].Code != cli.DiagnosticRemovedValue {
			t.Fatalf("invalid diagnostic replacement premise: ds[0].Code = %v, want %v", ds[0].Code, cli.DiagnosticRemovedValue)
		}
		if ds[0].Declaration != (cli.DeclarationIdentity{
			Kind:             cli.DeclarationKindValueDomainEntry,
			ValueDomainEntry: old,
		}) {
			t.Fatal("invalid diagnostic replacement premise: ds[0].Declaration != (cli.DeclarationIdentity{    Kind:             cli.DeclarationKindValueDomainEntry,    ValueDomainEntry: old,   }) = true, want false")
		}
		if ds[0].Replacement == nil || ds[0].Replacement.Target != want {
			t.Fatal("invalid diagnostic replacement premise: ds[0].Replacement == nil || ds[0].Replacement.Target != want = true, want false")
		}
		if !ds[0].Sensitive {
			t.Fatal("invalid diagnostic replacement premise: ds[0].Sensitive = false, want true")
		}
	}
	check(i.Diagnostics)
	check(cli.Diagnostics(err).Diagnostics)
	proof.Require(t, clitest.FailsWith(diagnostic.Present()), diagnostic.ReplacedBy(clitest.ValueDomainEntryByID(current)))
	detached := clitest.Diagnostics(err)
	detached.Require(t, diagnostic.ReplacedBy(clitest.ValueDomainEntryByID(current)))
}

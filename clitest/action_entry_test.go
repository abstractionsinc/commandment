package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestActionEntryAuthorityAcrossOperations(t *testing.T) {
	t.Parallel()
	release := cli.ReleaseLifecycle{
		IntroducedIn: "1",
		DeprecatedIn: "2",
		RemovedIn:    "3",
	}
	run := func(context.Context, *struct{}) error { return nil }
	definition := cli.Definition[struct{}]{
		Name:    "tool",
		Release: cli.Release.Ordered("3", "1", "2", "3"),
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Help: cli.HelpConfig{
			ReplaceEntries: func(entries *cli.HelpActionEntries) {
				entries.Long("help")
				entries.Command("help")
				entries.Long("legacy").Hidden().Release(release)
			},
		},
		Run: run,
	}
	app := clitest.Compile(t, definition)
	s := clitest.Schema(app)
	options := cli.ReferenceOptions{
		Visibility: cli.ReferenceVisibilityAll,
	}
	r := clitest.Reference(app, options)
	ctx := t.Context()
	i := clitest.Inspect(ctx, app, cli.InspectionRequest{})
	schema := s.Schema()
	root := clitest.RootCommand()
	entries := schema.Commands[schema.Root].ActionEntries
	if len(entries) != 4 {
		t.Fatalf("invalid action entry premise (check 1): len(entries) = %d, want %d", len(entries), 4)
	}
	if schema.ActionEntries[entries[0]].Long != "--help" {
		t.Fatal("invalid action entry premise (check 2): schema.ActionEntries[entries[0]].Long != \"--help\" = true, want false")
	}
	if schema.ActionEntries[entries[2]].Long != "--legacy" {
		t.Fatal("invalid action entry premise (check 3): schema.ActionEntries[entries[2]].Long != \"--legacy\" = true, want false")
	}

	help := clitest.ActionEntryByID(entries[0])
	old := clitest.ActionEntryByID(entries[2])
	version := clitest.ActionEntryByID(entries[3])
	command := clitest.ActionEntryByID(entries[1])
	helpEntries := root.ActionEntries(cli.InvocationActionHelp)
	missing := clitest.ActionEntryByID(999999)
	ref, err := r.Reference()
	if err != nil {
		t.Fatal("invalid reference action premise (check 1): err is non-nil, want nil")
	}
	if !ref.ActionEntries[entries[0]].Available {
		t.Fatal("invalid reference action premise (check 2): ref.ActionEntries[entries[0]].Available = false, want true")
	}
	if ref.ActionEntries[entries[2]].Available {
		t.Fatal("invalid reference action premise (check 3): ref.ActionEntries[entries[2]].Available = true, want false")
	}
	if ref.ActionEntries[entries[2]].Visible {
		t.Fatal("invalid reference action premise (check 4): ref.ActionEntries[entries[2]].Visible = true, want false")
	}

	inspected, err := i.Inspection()
	if err != nil {
		t.Fatal("invalid inspection action premise (check 1): err is non-nil, want nil")
	}
	if !inspected.ActionEntries[entries[0]].Available {
		t.Fatal("invalid inspection action premise (check 2): inspected.ActionEntries[entries[0]].Available = false, want true")
	}
	if inspected.ActionEntries[entries[2]].Available {
		t.Fatal("invalid inspection action premise (check 3): inspected.ActionEntries[entries[2]].Available = true, want false")
	}
	if inspected.ActionEntries[entries[2]].Visible {
		t.Fatal("invalid inspection action premise (check 4): inspected.ActionEntries[entries[2]].Visible = true, want false")
	}

	checks := []clitest.DeclarationExpectation{help.Exists(), missing.DoesNotExist(), root.ActionEntryAt(0).Exists(), root.ActionEntryAt(9).DoesNotExist(), help.Kind(cli.ActionEntryFlag), old.Hidden(), help.Lifecycle(cli.LifecycleStateCurrent), old.Lifecycle(cli.LifecycleStateRemoved), help.Origin(cli.DeclarationOriginApplication), old.ReleaseLifecycle(release), version.Origin(cli.DeclarationOriginFrontend)}
	for _, e := range checks {
		s.Require(t, e)
		r.Require(t, e)
		i.Require(t, e)
	}
	s.Require(t, root.ActionEntriesExactly(help, command, old, version), helpEntries.Exactly(help, command, old))
	r.Require(t, root.ActionEntriesExactly(help, command, version), helpEntries.Exactly(help, command))
	i.Require(t, root.ActionEntriesExactly(help, command, version), helpEntries.Exactly(help, command))
	effective := []clitest.EffectiveDeclarationExpectation{help.Available(), help.Visible(), old.Unavailable(), old.NotVisible()}
	for _, e := range effective {
		r.Require(t, e)
		i.Require(t, e)
	}
}

func TestActionEntryProofUsesClosedCatalogDespiteDiagnosticLimit(t *testing.T) {
	t.Parallel()
	type config struct{ A, B bool }
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		Run: run,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.Bool(&root.Config.A).Occurrences(cli.Count.OneOrMore()).Long("a")
			root.Flags.Bool(&root.Config.B).Occurrences(cli.Count.OneOrMore()).Long("b")
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Limits: cli.AnalysisLimits{
			Diagnostics: 1,
		},
	}
	proof := clitest.Inspect(ctx, app, request)
	observed, err := proof.Inspection()
	if err == nil {
		t.Fatal("invalid truncated premise (check 1): err is nil, want non-nil")
	}
	if !observed.Truncated {
		t.Fatal("invalid truncated premise (check 2): observed.Truncated = false, want true")
	}
	if len(observed.Diagnostics) != 1 {
		t.Fatalf("invalid truncated premise (check 3): len(observed.Diagnostics) = %d, want %d", len(observed.Diagnostics), 1)
	}

	failure := clitest.FailsWith(clitest.DiagnosticAt(0).Present())
	proof.Require(t, failure, clitest.InspectionTruncated())
	missing := clitest.ActionEntryByID(999999)
	root := clitest.RootCommand()
	// This static catalog is closed even though Diagnostic discovery stopped.
	for _, command := range observed.Commands {
		if command.NamespaceCompleteness != cli.CommandNamespaceComplete {
			t.Fatal("expected a closed static command namespace")
		}
	}
	if _, ok := observed.ActionEntries[999999]; ok {
		t.Fatal("unexpected action entry")
	}
	proof.Require(t, failure, missing.DoesNotExist())

	// The effective root owner body is retained independently of the global
	// catalog, so an out-of-range owner-local index is definite absence.
	proof.Require(t, failure, root.ActionEntryAt(99).DoesNotExist())
}

// TestActionEntryHomogeneousProperties proves the converted typed carriers against a real
// compiled application across static and effective observations.
func TestActionEntryHomogeneousProperties(t *testing.T) {
	t.Parallel()
	type config struct{}
	release := cli.ReleaseLifecycle{
		IntroducedIn: "1.0.0",
		DeprecatedIn: "2.0.0",
		RemovedIn:    "9.0.0",
	}
	definition := cli.Definition[config]{
		Name:    "action-entry-properties",
		Release: cli.Release.SemVer("2.0.0"),
		Help: cli.HelpConfig{
			ReplaceEntries: func(entries *cli.HelpActionEntries) {
				helpFlag := entries.Long("help").Description(cli.Description{
					Short: "show help",
				})
				entries.Command("help").Description(cli.Description{
					Short: "show command help",
				})
				entries.Long("legacy-help").Hidden().Release(release).ReplacedBy(helpFlag)
			},
		},
		Version: cli.VersionConfig{
			Disabled: true,
		},
	}
	app := clitest.Compile(t, definition)
	helpEntries := clitest.RootCommand().ActionEntries(cli.InvocationActionHelp)
	helpFlag := helpEntries.Long("--help")
	helpCommand := helpEntries.Command("help")
	legacyHelp := helpEntries.Long("--legacy-help")

	schema := clitest.Schema(app)
	schemaExpectations := []clitest.SchemaExpectation{
		helpFlag.Exists(),
		helpFlag.Kind(cli.ActionEntryFlag),
		helpFlag.Origin(cli.DeclarationOriginApplication),
		helpFlag.Lifecycle(cli.LifecycleStateCurrent),
		legacyHelp.Exists(),
		legacyHelp.Kind(cli.ActionEntryFlag),
		legacyHelp.Hidden(),
		legacyHelp.Origin(cli.DeclarationOriginApplication),
		legacyHelp.ReleaseLifecycle(release),
		legacyHelp.Lifecycle(cli.LifecycleStateDeprecated),
	}
	schema.Require(t, schemaExpectations...)
	options := cli.ReferenceOptions{
		Visibility: cli.ReferenceVisibilityAll,
	}
	reference := clitest.Reference(app, options)
	referenceExpectations := []clitest.ReferenceExpectation{
		helpEntries.Exactly(helpFlag, helpCommand, legacyHelp),
		helpFlag.Available(),
		helpFlag.Visible(),
		legacyHelp.Exists(),
		legacyHelp.Available(),
	}
	reference.Require(t, referenceExpectations...)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--help"},
	}
	proof := clitest.Inspect(ctx, app, request)
	inspectionExpectations := []clitest.InspectionExpectation{
		helpEntries.Exactly(helpFlag, helpCommand, legacyHelp),
		helpFlag.Exists(),
		helpFlag.Kind(cli.ActionEntryFlag),
		helpFlag.Available(),
		helpFlag.Visible(),
		legacyHelp.Exists(),
		legacyHelp.Hidden(),
		legacyHelp.Available(),
	}
	proof.Require(t, inspectionExpectations...)
}

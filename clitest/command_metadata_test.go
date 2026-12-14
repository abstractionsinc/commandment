package clitest_test

import (
	"context"
	"io"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestCommandMetadataAcrossOperations(t *testing.T) {
	t.Parallel()
	type rootConfig struct{ Required, Optional, State string }
	type config struct {
		RequiredCopy   string
		OptionalCopy   cli.OptionalValue[string]
		StateCopy      cli.OptionalValue[cli.ValueState]
		Locale         cli.Locale
		Selection      cli.CommandSelection
		Directory      string
		Stdin          io.Reader
		Stdout, Stderr io.Writer
	}
	definition := cli.Definition[rootConfig]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
		ShellCompletion: cli.ShellCompletion{
			Disabled: true,
		},
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			root.Dialect.FlagOrder(cli.FlagOrderInterspersed)
			root.Dialect.ShortFlagClustering(cli.ShortFlagClusteringEnabled)
			root.Dialect.FlagMatching(cli.NameMatchingUniquePrefix)
			root.Dialect.CommandMatching(cli.NameMatchingExact)
			root.Dialect.FlagNormalization(cli.NameNormalizationASCIICaseFold)
			root.Dialect.CommandNormalization(cli.NameNormalizationExact)
			root.Dialect.DashlessFlags(cli.DashlessFlagModeInitialCluster)
			root.Dialect.EndOfOptions("--", "++")
			root.Dialect.ResponseFiles(true)
			required := root.Values.String(&root.Config.Required)
			optional := root.Values.String(&root.Config.Optional)
			state := root.Values.String(&root.Config.State)
			root.Values.Default(required, "r")
			root.Flags.ValueFor(required).Long("required")
			root.Flags.ValueFor(optional).Long("optional")
			root.Flags.ValueFor(state).Long("state")
			run := func(context.Context, *config) error { return nil }
			command := cli.Command[config]{
				Name: "child",
				Declare: func(child *cli.CommandBuilder[config]) {
					child.Access.Value(required, &child.Config.RequiredCopy)
					child.Access.OptionalValue(optional, &child.Config.OptionalCopy)
					child.Access.ValueState(state, &child.Config.StateCopy)
					child.Access.Locale(&child.Config.Locale)
					child.Access.CommandSelection(&child.Config.Selection)
					child.Access.WorkingDirectory(&child.Config.Directory)
					child.Access.Stdin(&child.Config.Stdin)
					child.Access.Stdout(&child.Config.Stdout)
					child.Access.Stderr(&child.Config.Stderr)
				},
				Run: run,
			}
			root.Subcommands.Command(command)
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		diagnostics := cli.Diagnostics(err)
		t.Fatalf("invalid metadata fixture: %v, %+v", err, diagnostics)
	}
	root := clitest.RootCommand()
	child := root.Command("child")
	dialect := cli.CommandDialect{
		FlagOrder:            cli.FlagOrderInterspersed,
		ShortFlagClustering:  cli.ShortFlagClusteringEnabled,
		FlagMatching:         cli.NameMatchingUniquePrefix,
		CommandMatching:      cli.NameMatchingExact,
		FlagNormalization:    cli.NameNormalizationASCIICaseFold,
		CommandNormalization: cli.NameNormalizationExact,
		DashlessFlags:        cli.DashlessFlagModeInitialCluster,
		EndOfOptions:         []string{"--", "++"},
		ResponseFiles:        true,
	}
	required := root.Flag("--required").Value()
	optional := root.Flag("--optional").Value()
	state := root.Flag("--state").Value()
	access := clitest.ExecutionAccess{
		Values:           []clitest.ValueLocator{required},
		OptionalValues:   []clitest.ValueLocator{optional},
		ValueStates:      []clitest.ValueLocator{state},
		Locale:           true,
		CommandSelection: true,
		WorkingDirectory: true,
		Stdin:            true,
		Stdout:           true,
		Stderr:           true,
	}
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"child"},
	}
	inspection := clitest.Inspect(ctx, app, request)
	// Each captured expectation must retain the original caller slices.
	dialectExpectation := root.EffectiveDialect(dialect)
	accessExpectation := child.ExecutionAccessExactly(access)
	dialect.EndOfOptions[0] = "mutated"
	access.Values[0] = optional
	access.OptionalValues[0] = state
	access.ValueStates[0] = required
	schema.Require(t, dialectExpectation, accessExpectation, root.Origin(cli.DeclarationOriginApplication))
	reference.Require(t, dialectExpectation, accessExpectation, root.Origin(cli.DeclarationOriginApplication))
	inspection.Require(t, dialectExpectation, accessExpectation, root.Origin(cli.DeclarationOriginApplication))
}

func TestCommandMetadataUsesClosedCatalogUnderDiagnosticLimit(t *testing.T) {
	t.Parallel()
	type config struct{ A, B bool }
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Disabled: true,
		},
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
	artifact, err := proof.Inspection()
	if err == nil {
		t.Fatal("invalid truncation premise (check 1): err is nil, want non-nil")
	}
	if !artifact.Truncated {
		t.Fatal("invalid truncation premise (check 2): artifact.Truncated = false, want true")
	}

	failure := clitest.FailsWith(clitest.DiagnosticAt(0).Present())
	proof.Require(t, failure)
	missing := clitest.CommandByID(999999)
	if _, ok := artifact.Commands[999999]; ok {
		t.Fatal("unexpected command")
	}
	proof.Require(t, failure, missing.DoesNotExist())
}

func TestCommandMetadataProducerRejectsDuplicateCanonicalPaths(t *testing.T) {
	t.Parallel()
	for _, second := range []string{"duplicate", "distinct"} {
		t.Run(second, func(t *testing.T) {
			t.Parallel()
			definition := cli.Definition[struct{}]{
				Name: "tool",
				Declare: func(root *cli.CommandBuilder[struct{}]) {
					root.Subcommands.Command(cli.Command[struct{}]{
						Name: "duplicate",
					})
					root.Subcommands.Command(cli.Command[struct{}]{
						Name: second,
					})
				},
			}
			app, err := cli.Compile(definition)
			if second == "duplicate" {
				if err == nil {
					t.Fatal("CLI published duplicate canonical command paths")
				}
				return
			}
			if err != nil {
				t.Fatalf("distinct commands rejected: %v", err)
			}
			schema := clitest.Schema(app)
			schema.Require(t, clitest.Command("duplicate").Origin(cli.DeclarationOriginApplication), clitest.Command("distinct").Origin(cli.DeclarationOriginApplication))
		})
	}
}

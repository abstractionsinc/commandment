package clitest_test

import (
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestDeclarationCommandAndActionEntries(t *testing.T) {
	t.Parallel()
	app := declarationApplication(t)
	schemaResult := clitest.Schema(app)
	schema := schemaResult.Schema()
	rootID := schema.Root
	rootEntries := schema.Commands[rootID].CommandEntries
	if len(rootEntries) != 9 {
		t.Fatalf("compiled root entry oracle = %d entries, want 9", len(rootEntries))
	}
	root := clitest.RootCommand()
	svc := clitest.Command("svc")
	service := root.Alias("service")
	legacyAlias := root.Alias("legacy-svc")
	quick := root.Shortcut("quick")
	faster := root.Shortcut("faster")
	if len(schema.Commands[declarationCommandID(t, schema, "deploy")].CommandEntries) != 0 {
		t.Fatalf("compiled deploy entry oracle is not empty")
	}
	entries2 := []clitest.CommandEntryLocator{
		svc.CanonicalEntry(),
		service,
		legacyAlias,
		clitest.Command("internal").CanonicalEntry(),
		clitest.Command("legacy").CanonicalEntry(),
		clitest.Command("retired").CanonicalEntry(),
		clitest.Command("deploy").CanonicalEntry(),
		quick,
		faster,
	}
	schemaExpectations2 := []clitest.SchemaExpectation{
		root.EntriesExactly(entries2...),
		root.EntryAt(0).Kind(cli.CommandEntryCanonical),
		root.EntryAt(1).Kind(cli.CommandEntryAlias),
		root.EntryAt(2).Kind(cli.CommandEntryAlias),
		root.EntryAt(7).Kind(cli.CommandEntryShortcut),
		root.EntryAt(8).Kind(cli.CommandEntryShortcut),
		root.EntryAt(99).DoesNotExist(),
		svc.CanonicalEntry().Kind(cli.CommandEntryCanonical),
		svc.CanonicalEntry().Targets(svc),
		svc.CanonicalEntry().Origin(cli.DeclarationOriginApplication),
		svc.CanonicalEntry().NotReplaced(),
		service.Kind(cli.CommandEntryAlias),
		service.Targets(svc),
		service.SourceDescription(cli.Description{
			Short: "service alias",
		}),
		service.NotReplaced(),
		legacyAlias.Hidden(),
		quick.Kind(cli.CommandEntryShortcut),
		quick.Targets(clitest.Command("deploy")),
		quick.ReplacedBy(faster),
		quick.Lifecycle(cli.LifecycleStateDeprecated),
		faster.Kind(cli.CommandEntryShortcut),
		faster.Targets(clitest.Command("deploy")),
		faster.NotReplaced(),
		faster.Lifecycle(cli.LifecycleStateCurrent),
	}
	schemaResult.Require(t, schemaExpectations2...)

	helpEntries := root.ActionEntries(cli.InvocationActionHelp)
	helpFlag := helpEntries.Long("--help")
	helpCommand := helpEntries.Command("help")
	legacyHelp := helpEntries.Long("--legacy-help")
	helpFlagID := declarationActionEntryID(t, schema, cli.InvocationActionHelp, "--help", false)
	helpCommandID := declarationActionEntryID(t, schema, cli.InvocationActionHelp, "help", true)
	schemaExpectations := []clitest.SchemaExpectation{
		helpFlag.Exists(),
		helpFlag.Kind(cli.ActionEntryFlag),
		helpFlag.Placement(cli.FlagPlacementSubtree),
		helpFlag.Origin(cli.DeclarationOriginApplication),
		helpFlag.HasSourceShortDescription(),
		helpFlag.SourceDescription(cli.Description{
			Short: "show help",
		}),
		helpFlag.NotReplaced(),
		helpCommand.Exists(),
		helpCommand.Kind(cli.ActionEntryCommand),
		helpCommand.Origin(cli.DeclarationOriginApplication),
		helpCommand.NotReplaced(),
		legacyHelp.Exists(),
		legacyHelp.Kind(cli.ActionEntryFlag),
		legacyHelp.Hidden(),
		legacyHelp.Placement(cli.FlagPlacementCommand),
		legacyHelp.ReplacedBy(helpFlag),
		clitest.ActionEntryByID(helpFlagID).Kind(cli.ActionEntryFlag),
		clitest.ActionEntryByID(helpCommandID).Kind(cli.ActionEntryCommand),
		helpEntries.Literal("--help").DoesNotExist(),
	}
	schemaResult.Require(t, schemaExpectations...)
	options := cli.ReferenceOptions{
		Visibility: cli.ReferenceVisibilityAll,
	}
	reference2 := clitest.Reference(app, options)
	referenceExpectations := []clitest.ReferenceExpectation{
		helpFlag.Exists(),
		helpFlag.Kind(cli.ActionEntryFlag),
		legacyHelp.Hidden(),
		legacyHelp.ReplacedBy(helpFlag),
	}
	reference2.Require(t, referenceExpectations...)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--profile", "prod"},
	}
	inspection := clitest.Inspect(ctx, app, request)
	inspectionExpectations := []clitest.InspectionExpectation{
		helpFlag.Exists(),
		helpFlag.Available(),
		helpFlag.Visible(),
		legacyHelp.Hidden(),
		legacyHelp.ReplacedBy(helpFlag),
	}
	inspection.Require(t, inspectionExpectations...)
}

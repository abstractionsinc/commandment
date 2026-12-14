package clitest_test

import (
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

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

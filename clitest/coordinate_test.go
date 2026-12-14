package clitest_test

import (
	"context"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// These proofs use only consumer-facing APIs. The source law additionally
// requires that each selector carry only one private coordinate, which is
// established by the source-shape check in the assignment return.
func TestCoordinateFamiliesRetainExactAndScopedIdentity(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "alienctl",
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[struct{}]) {
				form.Literal("serve")
			})
			root.Subcommands.Command(cli.Command[struct{}]{
				Name: "leaf",
			}).Default()
			provideCommands := func(context.Context, *cli.CommandBatch[struct{}]) error {
				return nil
			}
			root.Subcommands.CommandsFrom(provideCommands)
		},
	}
	app := clitest.Compile(t, definition)
	proofSchema := clitest.Schema(app)
	schema := proofSchema.Schema()
	if len(schema.CommandOrder) == 0 {
		t.Fatal("missing root command")
	}
	root := schema.Commands[schema.CommandOrder[0]]
	if len(root.ArgumentForms) != 1 {
		t.Fatalf("unexpected declaration coordinate collections (check 1): len(root.ArgumentForms) = %d, want %d", len(root.ArgumentForms), 1)
	}
	if len(root.CommandDefaults) != 1 {
		t.Fatalf("unexpected declaration coordinate collections (check 2): len(root.CommandDefaults) = %d, want %d", len(root.CommandDefaults), 1)
	}
	if len(root.CommandProviders) != 1 {
		t.Fatalf("unexpected declaration coordinate collections (check 3): len(root.CommandProviders) = %d, want %d", len(root.CommandProviders), 1)
	}

	schema2 := clitest.Schema(app)
	schemaExpectations := []clitest.SchemaExpectation{
		clitest.ArgumentFormByID(root.ArgumentForms[0]).Exists(),
		clitest.RootCommand().ArgumentFormAt(0).Exists(),
		clitest.CommandDefaultByID(root.CommandDefaults[0]).Exists(),
		clitest.RootCommand().DefaultAt(0).Exists(),
		clitest.CommandProviderByID(root.CommandProviders[0]).Exists(),
		clitest.RootCommand().ProviderAt(0).Exists(),
	}
	schema2.Require(t, schemaExpectations...)
}

func TestHelpSelectionUsesTextOrIndexWithoutChangingPresentation(t *testing.T) {
	t.Parallel()
	page := cli.HelpPage{
		CommandGroups: []cli.HelpCommandGroup{
			{
				Title: "Commands",
				Commands: []cli.HelpCommand{
					{
						Name: "serve",
					},
				},
			},
		},
		FlagGroups: []cli.HelpFlagGroup{
			{
				Title: "Options",
			},
		},
	}
	helpPresentationExpectations := []clitest.HelpPresentationExpectation{
		clitest.HelpCommandGroup("Commands").Exists(),
		clitest.HelpCommandGroupAt(0).Exists(),
		clitest.HelpCommandGroup("Commands").Command("serve").Exists(),
		clitest.HelpCommandGroupAt(0).CommandAt(0).Exists(),
		clitest.HelpFlagGroup("Options").Exists(),
		clitest.HelpFlagGroupAt(0).Exists(),
	}
	clitest.RequireHelpPresentation(t, page, helpPresentationExpectations...)
}

func TestDiagnosticAndNoticeCoordinateFilters(t *testing.T) {
	t.Parallel()
	diagnostics, _ := inputRejectionObservation(t, false)
	diagnosticReportExpectations := []clitest.DiagnosticReportExpectation{
		clitest.Diagnostic(cli.DiagnosticInvalidValue).Present(),
		clitest.DiagnosticAt(0).Present(),
		clitest.Diagnostic(cli.DiagnosticInvalidValue).Rejection().Code(cli.InputRejectionCode("choice")),
	}
	diagnostics.Require(t, diagnosticReportExpectations...)

	advisory := cli.Advisory{
		Code:     "coordinate-check",
		Severity: cli.NoticeSeverityInformation,
		Message:  "coordinate-check",
	}
	type config struct{ Value string }
	run := func(context.Context, *config) error { return nil }
	definition := cli.Definition[config]{
		Name: "alienctl",
		Run:  run,
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Value).Long("value")
			root.Advisory.Always(advisory)
		},
	}
	app := clitest.Compile(t, definition)
	ctx := t.Context()
	request := cli.InspectionRequest{
		Args: []string{"--value", "alpha"},
	}
	observation := clitest.Inspect(ctx, app, request)
	inspection, err := observation.Inspection()
	if err != nil {
		t.Fatal("unexpected notice observation (check 1): err is non-nil, want nil")
	}
	if len(inspection.Notices) != 1 {
		t.Fatalf("unexpected notice observation (check 2): len(inspection.Notices) = %d, want %d", len(inspection.Notices), 1)
	}

	inspectionExpectations := []clitest.InspectionExpectation{
		clitest.Notice(cli.NoticeAdvisory).Advisory("coordinate-check").Present(),
		clitest.NoticeAt(0).Advisory("coordinate-check").Present(),
		clitest.NoticesExactly(clitest.NoticeAt(0)),
	}
	observation.Require(t, inspectionExpectations...)
}

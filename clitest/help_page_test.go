package clitest_test

import (
	"context"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type helpConfig struct {
	Mode   string
	Target string
}

func helpRenderedPage(t *testing.T) cli.HelpPage {
	t.Helper()
	var page cli.HelpPage
	render := func(_ context.Context, observed cli.HelpPage, _ cli.TextFormat) (string, error) {
		page = observed
		return "help\n", nil
	}
	definition := cli.Definition[helpConfig]{
		Name: "probe",
		Description: cli.Description{
			Short: "probe short description",
			Long:  "probe long description",
		},
		Examples: []cli.Example{{
			Description: "Scan one target.",
			CommandLine: "probe scan target",
		}},
		Help: cli.HelpConfig{
			Renderer: render,
		},
		Declare: func(root *cli.CommandBuilder[helpConfig]) {
			root.Subcommands.HelpGroup("Top commands", func(subcommands *cli.Subcommands[helpConfig]) {
				scan := cli.Command[helpConfig]{
					Name:    "scan",
					Aliases: cli.Aliases("sweep"),
					Description: cli.Description{
						Short: "Scan declared targets.",
					},
					Declare: func(scan *cli.CommandBuilder[helpConfig]) {
						modeDomain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
							tractor := values.Value("tractor", "tractor").Description("Use the tractor beam.")
							values.Value("warp", "warp").Description("Use a warp corridor.")
							values.Alias("beam", tractor)
						})
						mode := scan.Values.Value(&scan.Config.Mode, modeDomain)
						scan.Flags.HelpGroup("Scan options", func(flags *cli.Flags[helpConfig]) {
							method := flags.ValueFor(mode).ValueName("MODE").Description("Select the scan mode.")
							method.Long("mode")
							method.Short('m')
						}).OrderByName()
						scan.Arguments.Form(func(form *cli.ArgumentFormBuilder[helpConfig]) {
							form.String(&form.Config.Target, "TARGET").Description("Target identifier.")
						})
						scan.Subcommands.HelpGroup("Scan modes", func(subcommands *cli.Subcommands[helpConfig]) {
							subcommands.Command(cli.Command[helpConfig]{
								Name: "zulu",
							})
							subcommands.Command(cli.Command[helpConfig]{
								Name: "alpha",
							})
						}).OrderByName()
					},
				}
				subcommands.Command(scan)
			}).OrderByName()
		},
	}
	app := clitest.Compile(t, definition)
	var output strings.Builder
	request := cli.RunRequest{
		Args:   []string{"help", "sweep"},
		Stdout: &output,
	}
	ctx := t.Context()
	if err := app.Run(ctx, request); err != nil {
		t.Fatalf("Run(help sweep) error = %v", err)
	}
	if page.Kind != cli.HelpPageCommand {
		t.Fatalf("renderer observed kind=%v, want %v", page.Kind, cli.HelpPageCommand)
	}
	if page.Name != "scan" {
		t.Fatalf("renderer observed name=%q, want scan", page.Name)
	}

	return page
}

func helpDefaultLabels() cli.HelpLabels {
	labels := cli.HelpLabels{
		Usage:         "Usage",
		Commands:      "Commands",
		Arguments:     "Arguments",
		Flags:         "Flags",
		GlobalFlags:   "Global flags",
		Aliases:       "Aliases",
		Environment:   "Environment",
		Default:       "default",
		Required:      "required",
		Optional:      "optional",
		Deprecated:    "deprecated",
		Examples:      "Examples",
		Alias:         "alias",
		Shortcut:      "shortcut",
		Values:        "Values",
		Keys:          "Keys",
		Syntax:        "Syntax",
		AliasFor:      "alias for",
		Use:           "use",
		ImplicitValue: "Implicit value",
		FixedValue:    "Fixed value",
	}
	return labels
}

// The page is produced by a real compiled application and rendered by its
// public HelpRenderer. These propositions prove the supplied page's
// presentation facts through the public clitest vocabulary.
func TestHelpRenderedPagePresentation(t *testing.T) {
	t.Parallel()
	page := helpRenderedPage(t)
	labels := helpDefaultLabels()
	scanMode := clitest.HelpFlagGroup("Scan options").Flag("--mode")
	expectations := []clitest.HelpPresentationExpectation{
		clitest.HelpUsageExactly("probe scan [flags] <TARGET>"),
		clitest.HelpLabels(labels),
		clitest.HelpSelectedPathExactly("scan"),
		clitest.HelpRequestedPathExactly("sweep"),
		clitest.HelpCommandGroupAt(0).Title("Scan modes"),
		clitest.HelpCommandGroup("Scan modes").Kind(cli.HelpGroupDeclared),
		clitest.HelpCommandGroup("Scan modes").Order(cli.HelpGroupOrderName),
		clitest.HelpCommandGroup("Scan modes").CommandCount(2),
		clitest.HelpCommandGroup("Scan modes").CommandAt(0).Name("alpha"),
		clitest.HelpCommandGroup("Scan modes").CommandAt(1).Name("zulu"),
		clitest.HelpCommandGroup("Scan modes").Command("alpha").Kind(cli.HelpCommandCanonical),
		clitest.HelpFlagGroupAt(0).Title("Scan options"),
		clitest.HelpFlagGroup("Scan options").Order(cli.HelpGroupOrderName),
		clitest.HelpFlagGroup("Scan options").FlagCount(1),
		clitest.HelpFlagGroup("Global flags").Title("Global flags"),
		clitest.HelpFlagGroup("Global flags").Order(cli.HelpGroupOrderDeclaration),
		clitest.HelpFlagGroup("Global flags").FlagCount(2),
		scanMode.OwnerPathExactly("scan"),
		scanMode.SpellingCount(2),
		scanMode.SpellingAt(0).Spelling(cli.FlagSpelling{
			Kind:      cli.FlagSpellingLong,
			Text:      "--mode",
			ValueMode: cli.FlagValueModeRequired,
			ValueForms: []cli.FlagValueForm{
				cli.FlagValueFormSeparate,
				cli.FlagValueFormAssigned,
			},
		}),
		scanMode.SpellingAt(1).Spelling(cli.FlagSpelling{
			Kind:      cli.FlagSpellingShort,
			Text:      "-m",
			ValueMode: cli.FlagValueModeRequired,
			ValueForms: []cli.FlagValueForm{
				cli.FlagValueFormSeparate,
				cli.FlagValueFormJoined,
			},
		}),
		scanMode.SpellingAt(0).NotReplaced(),
		clitest.HelpFlagSpelling("--mode").Exists(),
		clitest.HelpFlagSpelling("-m").Exists(),
		clitest.HelpFlagGroup("Global flags").ActionFlag("--help").OwnerPathExactly(),
		clitest.HelpFlagGroup("Global flags").ActionFlag("-h").Exists(),
		scanMode.ValueDomainEntryCount(cli.ValueDomainUseDestination, 3),
		scanMode.ValueDomainEntryAt(cli.ValueDomainUseDestination, 0).Name("tractor"),
		scanMode.ValueDomainEntryAt(cli.ValueDomainUseDestination, 1).Name("warp"),
		scanMode.ValueDomainEntryAt(cli.ValueDomainUseDestination, 2).Name("beam"),
		clitest.HelpValueDomainEntry("tractor").Kind(cli.ValueDomainEntryCanonical),
		clitest.HelpValueDomainEntry("tractor").Description("Use the tractor beam."),
		clitest.HelpValueDomainEntry("warp").Description("Use a warp corridor."),
		clitest.HelpValueDomainEntry("beam").Kind(cli.ValueDomainEntryAlias),
		clitest.HelpValueDomainEntry("beam").Description("Use the tractor beam."),
		clitest.HelpValueDomainEntry("beam").Canonical().Name("tractor"),
		clitest.HelpValueDomainEntry("beam").NotReplaced(),
	}
	clitest.RequireHelpPresentation(t, page, expectations...)
}

func TestHelpNoCanonicalOnCallerHeldPage(t *testing.T) {
	t.Parallel()
	page := cli.HelpPage{
		ValueDomainEntries: map[cli.ValueDomainEntryID]cli.HelpValueDomainEntry{
			1: {
				ID:   1,
				Kind: cli.ValueDomainEntryCanonical,
				Name: "standalone",
			},
		},
	}
	clitest.RequireHelpPresentation(t, page, clitest.HelpValueDomainEntry("standalone").NoCanonical())
}

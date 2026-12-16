package clitest_test

import (
	"context"
	"io"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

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

func TestHelpDescriptionPreservesMultilineAndMultibyteLiterals(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		actual string
	}{
		{
			name:   "newline",
			actual: "line\nnext",
		},
		{
			name:   "multibyte",
			actual: strings.Repeat("界", 300), //nolint:gosmopolitan // Multibyte localization fixture is the semantic subject.
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			type C struct{ V string }
			var page cli.HelpPage
			render := func(_ context.Context, p cli.HelpPage, _ cli.TextFormat) (string, error) { page = p; return "", nil }
			run := func(context.Context, *C) error { return nil }
			definition := cli.Definition[C]{
				Name: "tool",
				Help: cli.HelpConfig{
					Renderer: render,
				},
				Declare: func(b *cli.CommandBuilder[C]) {
					b.Flags.HelpGroup("Options", func(flags *cli.Flags[C]) { flags.String(&b.Config.V).Description(tc.actual).Long("value") })
				},
				Run: run,
			}
			app := clitest.Compile(t, definition)
			ctx := t.Context()
			request := cli.RunRequest{
				Args:   []string{"--help"},
				Stdout: io.Discard,
			}
			if err := app.Run(ctx, request); err != nil {
				t.Fatal(err)
			}
			var count int
			for _, g := range page.FlagGroups {
				if g.Title != "Options" {
					continue
				}
				for _, f := range g.Flags {
					count++
					if f.Description != tc.actual {
						t.Fatalf("fixture producer changed description: %q", f.Description)
					}
				}
			}
			if count != 1 {
				t.Fatal("bad premise")
			}
			locator := clitest.HelpFlagGroup("Options").Flag("--value")
			clitest.RequireHelpPresentation(t, page, locator.Description(tc.actual))
		})
	}
}

func TestHelpDescriptionPreservesUnicodeControlLiteral(t *testing.T) {
	t.Parallel()
	page := cli.HelpPage{
		FlagGroups: []cli.HelpFlagGroup{{
			Title: "Options",
			Flags: []cli.HelpFlag{{
				Description:   "\u0080",
				FlagSpellings: []cli.FlagSpellingID{1},
			}},
		}},
		FlagSpellings: map[cli.FlagSpellingID]cli.HelpFlagSpelling{1: {
			ID: 1,
			Spelling: cli.FlagSpelling{
				Text: "--value",
			},
		}},
	}
	locator := clitest.HelpFlagGroup("Options").Flag("--value")
	clitest.RequireHelpPresentation(t, page, locator.Description("\u0080"))
}

// A row-scoped spelling match is authoritative even when an unrelated
// spelling detail is missing.
func TestHelpRowIdentityDoesNotRequireGlobalSpellingClosure(t *testing.T) {
	t.Parallel()
	page := helpReplacementPage()
	delete(page.FlagSpellings, 2) // --new is the replacement target of --old.
	group := clitest.HelpFlagGroup("flags")

	clitest.RequireHelpPresentation(t, page, group.Flag("--old").Exists())
}

// The page is a public already-observed HelpPage supplied by an external
// consumer. This verifies clitest locator semantics, not how CLI creates Help.
func zeroHelpLocatorPage() cli.HelpPage {
	const (
		spellingID cli.FlagSpellingID     = 1
		entryID    cli.ValueDomainEntryID = 2
	)
	use := cli.HelpValueDomainUse{
		Kind:    cli.ValueDomainUseDestination,
		Entries: []cli.ValueDomainEntryID{entryID},
	}
	page := cli.HelpPage{
		CommandGroups: []cli.HelpCommandGroup{{
			Title: "",
			Commands: []cli.HelpCommand{{
				Name: "",
			}},
		}},
		ArgumentForms: []cli.HelpArgumentForm{
			{
				Terms: []cli.HelpArgumentTerm{{
					ValueDomainUses: []cli.HelpValueDomainUse{use},
				}},
			},
		},
		FlagGroups: []cli.HelpFlagGroup{
			{
				Title: "",
				Flags: []cli.HelpFlag{
					{
						FlagSpellings:   []cli.FlagSpellingID{spellingID},
						ValueDomainUses: []cli.HelpValueDomainUse{use},
					},
				},
			},
		},
		FlagSpellings: map[cli.FlagSpellingID]cli.HelpFlagSpelling{
			spellingID: {
				ID: spellingID,
				Spelling: cli.FlagSpelling{
					Text: "",
				},
			},
		},
		ValueDomainEntries: map[cli.ValueDomainEntryID]cli.HelpValueDomainEntry{
			entryID: {
				ID:   entryID,
				Name: "",
			},
		},
	}
	return page
}

func TestHelpLocatorZeroIndexAndEmptyNameCoordinates(t *testing.T) {
	t.Parallel()
	page := zeroHelpLocatorPage()
	valid := []clitest.HelpPresentationExpectation{
		clitest.HelpCommandGroupAt(0).Exists(),
		clitest.HelpArgumentFormAt(0).Exists(),
		clitest.HelpFlagGroupAt(0).Exists(),
		clitest.HelpCommandGroupAt(0).CommandAt(0).Exists(),
		clitest.HelpArgumentFormAt(0).TermAt(0).Exists(),
		clitest.HelpFlagGroupAt(0).FlagAt(0).Exists(),
		clitest.HelpFlagGroupAt(0).FlagAt(0).SpellingAt(0).Exists(),
		clitest.HelpArgumentFormAt(0).TermAt(0).ValueDomainEntryAt(cli.ValueDomainUseDestination, 0).Exists(),
		clitest.HelpFlagGroupAt(0).FlagAt(0).ValueDomainEntryAt(cli.ValueDomainUseDestination, 0).Exists(),
		clitest.HelpCommandGroup("").Exists(),
		clitest.HelpCommand("").Exists(),
		clitest.HelpFlagGroup("").Exists(),
		clitest.HelpFlagSpelling("").Exists(),
		clitest.HelpValueDomainEntry("").Exists(),
	}
	clitest.RequireHelpPresentation(t, page, valid...)
}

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

func TestHelpPageDescriptionAndExamples(t *testing.T) {
	t.Parallel()
	description := cli.Description{
		Short: "Copy files",
		Long:  "Copy from one directory to another",
	}
	first := cli.Example{
		Description: "Copy a file",
		CommandLine: "copy a b",
	}
	second := cli.Example{
		Description: "Copy a directory",
		CommandLine: "copy -r a b",
	}
	page := cli.HelpPage{
		Description: description,
		Examples:    []cli.Example{first, second},
	}
	input := []cli.Example{first, second}
	examples := clitest.HelpExamplesExactly(input...)
	input[0] = second
	clitest.RequireHelpPresentation(t, page, clitest.HelpDescription(description), examples)
}

// HelpPage is explicitly a detached public presentation artifact; callers may
// hand one already observed page to RequireHelpPresentation. Relational
// expectation semantics are proven at this public boundary, not evaluateHelp.
func TestHelpRelationsAndBoundActionEntryIdentity(t *testing.T) {
	t.Parallel()
	page := cli.HelpPage{
		Usage: []string{"alienctl", "alienctl run"},
		CommandGroups: []cli.HelpCommandGroup{
			{
				Title: "commands",
				Commands: []cli.HelpCommand{
					{
						Name:        "run",
						ActionEntry: 7,
					},
				},
			},
		},
		FlagGroups: []cli.HelpFlagGroup{
			{
				Title: "flags",
				Flags: []cli.HelpFlag{
					{
						ActionEntry: 9,
						ActionSpelling: cli.FlagSpelling{
							Text: "--act",
						},
					},
				},
			},
		},
		FlagSpellings: map[cli.FlagSpellingID]cli.HelpFlagSpelling{
			1: {
				ID: 1,
				Spelling: cli.FlagSpelling{
					Text: "--old",
				},
				Replacement: 2,
			},
			2: {
				ID: 2,
				Spelling: cli.FlagSpelling{
					Text: "--new",
				},
			},
		},
		ValueDomainEntries: map[cli.ValueDomainEntryID]cli.HelpValueDomainEntry{
			1: {
				ID:          1,
				Name:        "alias",
				Canonical:   2,
				Replacement: 3,
			},
			2: {
				ID:   2,
				Name: "canonical",
			},
			3: {
				ID:   3,
				Name: "replacement",
			},
		},
	}
	command := clitest.HelpCommandGroup("commands").Command("run")
	flag := clitest.HelpFlagGroup("flags").ActionFlag("--act")
	expectations := []clitest.HelpPresentationExpectation{
		clitest.HelpUsageExactly("alienctl", "alienctl run"),
		command.Exists(),
		command.ActionEntry(clitest.ActionEntryByID(7)),
		flag.ActionEntry(clitest.ActionEntryByID(9)),
		clitest.HelpFlagSpelling("--old").Replacement().Spelling(cli.FlagSpelling{
			Text: "--new",
		}),
		clitest.HelpValueDomainEntry("alias").Canonical().Name("canonical"),
		clitest.HelpValueDomainEntry("alias").Replacement().Name("replacement"),
	}
	clitest.RequireHelpPresentation(t, page, expectations...)
}

func TestHelpSelectorsResolveUniqueAndAbsentCoordinates(t *testing.T) {
	t.Parallel()
	page := cli.HelpPage{
		CommandGroups: []cli.HelpCommandGroup{
			{
				Title: "one",
				Commands: []cli.HelpCommand{{
					Name: "only",
					Description: cli.Description{
						Short: "first",
					},
				}},
			},
			{
				Title: "duplicate",
				Commands: []cli.HelpCommand{{
					Name: "same",
				}},
			},
			{
				Title: "duplicate",
				Commands: []cli.HelpCommand{{
					Name: "same",
				}},
			},
			{
				Title: "dupcommands",
				Commands: []cli.HelpCommand{{
					Name: "same",
				}, {
					Name: "same",
				}},
			},
		},
		FlagGroups: []cli.HelpFlagGroup{
			{
				Title: "flags",
				Flags: []cli.HelpFlag{{
					FlagSpellings: []cli.FlagSpellingID{1},
				}, {
					FlagSpellings: []cli.FlagSpellingID{2},
				}, {
					FlagSpellings: []cli.FlagSpellingID{3},
				}},
			},
			{
				Title: "duplicate",
			},
			{
				Title: "duplicate",
			},
		},
		FlagSpellings: map[cli.FlagSpellingID]cli.HelpFlagSpelling{
			1: {
				ID: 1,
				Spelling: cli.FlagSpelling{
					Text: "--one",
				},
			},
			2: {
				ID: 2,
				Spelling: cli.FlagSpelling{
					Text: "--duplicate",
				},
			},
			3: {
				ID: 3,
				Spelling: cli.FlagSpelling{
					Text: "--duplicate",
				},
			},
		},
		ValueDomainEntries: map[cli.ValueDomainEntryID]cli.HelpValueDomainEntry{1: {
			ID:          1,
			Name:        "one",
			Description: "first",
		}, 2: {
			ID:   2,
			Name: "duplicate",
		}, 3: {
			ID:   3,
			Name: "duplicate",
		}},
	}
	group := clitest.HelpCommandGroup("one")
	flags := clitest.HelpFlagGroup("flags")
	helpPresentationExpectations := []clitest.HelpPresentationExpectation{
		group.Exists(),
		group.CommandCount(1),
		group.Command("only").Description(cli.Description{
			Short: "first",
		}),
		group.Command("absent").DoesNotExist(),
		clitest.HelpCommandGroup("absent").DoesNotExist(),
		flags.Exists(),
		flags.FlagCount(3),
		flags.Flag("--one").SpellingCount(1),
		flags.Flag("--absent").DoesNotExist(),
		clitest.HelpFlagGroup("absent").DoesNotExist(),
		clitest.HelpFlagSpelling("--one").Spelling(cli.FlagSpelling{
			Text: "--one",
		}),
		clitest.HelpFlagSpelling("--absent").DoesNotExist(),
		clitest.HelpValueDomainEntry("one").Description("first"),
		clitest.HelpValueDomainEntry("absent").DoesNotExist(),
	}
	clitest.RequireHelpPresentation(t, page, helpPresentationExpectations...)
	clitest.RequireHelpPresentation(t, cli.HelpPage{}, clitest.HelpValueDomainEntry("").DoesNotExist())
}

package conformance

import (
	"context"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func helpMustCompilePublic[C any](t testing.TB, definition cli.Definition[C]) cli.Application {
	t.Helper()
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	return app
}

type helpZetaAlphaConfig struct {
	Zeta  bool
	Alpha bool
}

type helpZetaAlphaPlainConfig struct {
	Zeta  bool
	Alpha bool
	Plain bool
}

type helpEnabledConfig struct{ Enabled bool }

type helpModeConfig struct{ Mode string }

func TestDefaultHelpPreservesAuthoritativeOrderAndIsDeterministic(t *testing.T) {
	t.Parallel()
	runCalls := 0
	semanticApp := helpMustCompilePublic(t, cli.Definition[struct{}]{
		Name: "tool",
		Description: cli.Description{
			Short: "tool description",
		},
		Run: func(context.Context, *struct{}) error { runCalls++; return nil },
	})
	var helpBytes strings.Builder
	request := cli.RunRequest{Args: []string{"--help"}, Stdout: &helpBytes}
	if err := semanticApp.Run(t.Context(), request); err != nil || helpBytes.Len() == 0 || runCalls != 0 {
		t.Fatalf("static help boundary: err=%v bytes=%q handler calls=%d", err, helpBytes.String(), runCalls)
	}
	semanticReference := clitest.Reference(semanticApp, cli.ReferenceOptions{})
	semanticReference.Require(t,
		clitest.CommandsExactly(clitest.RootCommand(), clitest.Command("completion")),
	)
	zetaLong := cli.FlagSpellingID(1)
	zetaShort := cli.FlagSpellingID(2)
	alphaLong := cli.FlagSpellingID(3)
	page := cli.HelpPage{
		Description: cli.Description{
			Short: "ordered help",
		},
		Usage: []string{"tool z-first a-second"},
		Labels: cli.HelpLabels{
			Usage:     "Usage",
			Commands:  "Commands",
			Arguments: "Arguments",
			Flags:     "Flags",
		},
		CommandGroups: []cli.HelpCommandGroup{{
			Title: "Commands",
			Commands: []cli.HelpCommand{{
				Name: "zeta",
			}, {
				Name: "alpha",
			}},
		}},
		ArgumentForms: []cli.HelpArgumentForm{{Terms: []cli.HelpArgumentTerm{{
			Name: "ZETA",
		}, {
			Name: "ALPHA",
		}}}},
		FlagGroups: []cli.HelpFlagGroup{{
			Title: "Flags",
			Flags: []cli.HelpFlag{
				{
					FlagSpellings: []cli.FlagSpellingID{zetaLong, zetaShort},
				},
				{
					FlagSpellings: []cli.FlagSpellingID{alphaLong},
				},
			},
		}},
		FlagSpellings: map[cli.FlagSpellingID]cli.HelpFlagSpelling{
			zetaLong: {
				ID: zetaLong,
				Spelling: cli.FlagSpelling{
					Kind: cli.FlagSpellingLong,
					Text: "--zeta",
				},
			},
			zetaShort: {
				ID: zetaShort,
				Spelling: cli.FlagSpelling{
					Kind: cli.FlagSpellingShort,
					Text: "-z",
				},
			},
			alphaLong: {
				ID: alphaLong,
				Spelling: cli.FlagSpelling{
					Kind: cli.FlagSpellingLong,
					Text: "--alpha",
				},
			},
		},
		Examples: []cli.Example{
			{
				Description: "second lexical",
				CommandLine: "tool zeta",
			},
			{
				Description: "first lexical",
				CommandLine: "tool alpha",
			},
		},
	}
	first, err := cli.DefaultHelp(cli.DefaultHelpConfig{})(t.Context(), page, cli.TextFormat{})
	if err != nil {
		t.Fatalf("DefaultHelp() error = %v", err)
	}
	second, err := cli.DefaultHelp(cli.DefaultHelpConfig{})(t.Context(), page, cli.TextFormat{})
	if err != nil {
		t.Fatalf("second DefaultHelp() error = %v", err)
	}
	if first != second {
		t.Fatalf("DefaultHelp() nondeterministic:\nfirst=%q\nsecond=%q", first, second)
	}
	for _, pair := range [][2]string{{"zeta", "alpha"}, {"ZETA", "ALPHA"}, {"--zeta", "--alpha"}, {"-z", "--alpha"}, {"tool zeta", "tool alpha"}} {
		left, right := strings.Index(first, pair[0]), strings.Index(first, pair[1])
		if left < 0 || right < 0 || left >= right {
			t.Fatalf("authoritative order %q before %q not preserved in:\n%s", pair[0], pair[1], first)
		}
	}
}

func TestHelpGroupAuthoringMergesCompatibleReopenAndRejectsConflictsAndNesting(t *testing.T) {
	t.Parallel()
	type config = helpZetaAlphaConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.HelpGroup("Options", func(flags *cli.Flags[config]) {
				flags.Bool(&root.Config.Zeta).Long("zeta")
			}).OrderByName()
			root.Flags.HelpGroup("Options", func(flags *cli.Flags[config]) {
				flags.Bool(&root.Config.Alpha).Long("alpha")
			}).OrderByName()
		},
	}
	app := clitest.Compile(t, definition)
	group := clitest.RootCommand().HelpFlagGroup("Options")
	clitest.Schema(app).Require(t,
		group.Kind(cli.HelpGroupDeclared),
		group.Title("Options"),
		group.Order(cli.HelpGroupOrderName),
		group.FlagsExactly(clitest.RootCommand().Flag("--zeta"), clitest.RootCommand().Flag("--alpha")),
	)

	for _, test := range []struct {
		name    string
		declare func(*cli.CommandBuilder[config])
	}{
		{
			name: "conflicting reopen options",
			declare: func(root *cli.CommandBuilder[config]) {
				root.Flags.HelpGroup("Options", func(flags *cli.Flags[config]) { flags.Bool(&root.Config.Zeta).Long("zeta") })
				root.Flags.HelpGroup("Options", func(flags *cli.Flags[config]) { flags.Bool(&root.Config.Alpha).Long("alpha") }).OrderByName()
			},
		},
		{
			name: "nested group",
			declare: func(root *cli.CommandBuilder[config]) {
				root.Flags.HelpGroup("Outer", func(flags *cli.Flags[config]) {
					flags.HelpGroup("Inner", func(inner *cli.Flags[config]) { inner.Bool(&root.Config.Zeta).Long("zeta") })
				})
			},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			proof := clitest.CompileFails(t, cli.Definition[config]{
				Name:    "tool",
				Declare: test.declare,
			})
			proof.Require(t, clitest.Diagnostic(cli.DiagnosticInvalidDeclaration).Present())
		})
	}
}

func TestHelpPresentationOrderingHiddenEntriesAndActionSyntax(t *testing.T) {
	t.Parallel()
	type config = helpZetaAlphaPlainConfig
	var page cli.HelpPage
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Renderer: func(_ context.Context, got cli.HelpPage, _ cli.TextFormat) (string, error) {
				page = got
				return "help", nil
			},
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.HelpGroup("Options", func(flags *cli.Flags[config]) {
				flags.Bool(&root.Config.Zeta).Long("zeta")
				flags.Bool(&root.Config.Alpha).Long("alpha")
			}).OrderByName()
			root.Flags.Bool(&root.Config.Plain).Long("plain")
			root.Subcommands.Command(cli.Command[config]{
				Name: "child",
				Aliases: cli.CommandAliases{
					{
						Name: "visible",
					},
					{
						Name:   "secret",
						Hidden: true,
					},
				},
				Description: cli.Description{
					Short: "child description",
				},
				Declare: func(child *cli.CommandBuilder[config]) {
					child.Shortcut(cli.CommandShortcut{
						Name:   "silent",
						Args:   []string{"--help"},
						Hidden: true,
					})
				},
			})
		},
	}
	app := clitest.Compile(t, definition)
	declared := clitest.RootCommand().HelpFlagGroup("Options")
	clitest.Schema(app).Require(t,
		declared.Kind(cli.HelpGroupDeclared),
		declared.Order(cli.HelpGroupOrderName),
		declared.FlagsExactly(clitest.RootCommand().Flag("--zeta"), clitest.RootCommand().Flag("--alpha")),
	)

	var output strings.Builder
	request := cli.RunRequest{
		Args:   []string{"--help"},
		Stdout: &output,
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatalf("Run(--help) error = %v", err)
	}
	options := clitest.HelpFlagGroup("Options")
	defaults := clitest.HelpFlagGroupAt(1)
	clitest.RequireHelpPresentation(t, page,
		options.Kind(cli.HelpGroupDeclared),
		options.Order(cli.HelpGroupOrderName),
		options.FlagCount(2),
		options.FlagAt(0).SpellingAt(0).Spelling(cli.FlagSpelling{
			Kind:      cli.FlagSpellingLong,
			Text:      "--alpha",
			ValueMode: cli.FlagValueModeNone,
			FixedValue: &cli.ValueDefault{
				HasRepresentation: true, Scalar: &cli.ValueLiteral{
					Type: cli.ValueType{
						Kind: cli.ValueKindBool,
					},
					Text: "true",
				},
			},
		}),
		options.FlagAt(1).SpellingAt(0).Spelling(cli.FlagSpelling{
			Kind:      cli.FlagSpellingLong,
			Text:      "--zeta",
			ValueMode: cli.FlagValueModeNone,
			FixedValue: &cli.ValueDefault{
				HasRepresentation: true, Scalar: &cli.ValueLiteral{
					Type: cli.ValueType{
						Kind: cli.ValueKindBool,
					},
					Text: "true",
				},
			},
		}),
		defaults.Kind(cli.HelpGroupDefault),
		defaults.Flag("--plain").Exists(),
		defaults.ActionFlag("--help").Action(),
		defaults.ActionFlag("--help").ActionSpelling(cli.FlagSpelling{
			Kind:      cli.FlagSpellingLong,
			Text:      "--help",
			ValueMode: cli.FlagValueModeNone,
		}),
		defaults.ActionFlag("--help").SpellingCount(0),
		clitest.HelpCommand("child").Kind(cli.HelpCommandCanonical),
		clitest.HelpCommand("visible").Kind(cli.HelpCommandAlias),
		clitest.HelpCommand("secret").DoesNotExist(),
		clitest.HelpCommand("silent").DoesNotExist(),
	)
}

func TestHelpNormalizationClosesHiddenSpellingReplacementWithoutRenderingClosureOnlyNode(t *testing.T) {
	t.Parallel()
	type config = helpEnabledConfig
	var pages []cli.HelpPage
	definition := cli.Definition[config]{
		Name:    "tool",
		Release: cli.Release.SemVer("2.0.0"),
		Help: cli.HelpConfig{
			Renderer: func(_ context.Context, page cli.HelpPage, _ cli.TextFormat) (string, error) {
				pages = append(pages, page)
				return "help", nil
			},
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			flag := root.Flags.Bool(&root.Config.Enabled)
			old := flag.Long("old").Release(cli.ReleaseLifecycle{
				DeprecatedIn: "2.0.0",
			})
			replacement := flag.Long("new").Hidden()
			old.ReplacedBy(replacement)
			flag.Long("private").Hidden()
		},
	}
	app := clitest.Compile(t, definition)
	old := clitest.RootCommand().Flag("--old").Spelling("--old")
	newSpelling := clitest.RootCommand().Flag("--old").Spelling("--new")
	private := clitest.RootCommand().Flag("--old").Spelling("--private")
	clitest.Schema(app).Require(t,
		old.ReplacedBy(newSpelling),
		newSpelling.Hidden(),
		private.Hidden(),
	)
	var output strings.Builder
	request := cli.RunRequest{
		Args:   []string{"--help"},
		Stdout: &output,
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatalf("Run(--help): %v", err)
	}
	if len(pages) != 1 {
		t.Fatalf("renderer pages = %d", len(pages))
	}
	expect := []clitest.HelpPresentationExpectation{
		clitest.HelpFlagGroupAt(0).Flag("--old").Ordinary(),
		clitest.HelpFlagGroupAt(0).Flag("--old").SpellingCount(1),
		clitest.HelpFlagSpelling("--old").Exists(),
		clitest.HelpFlagSpelling("--old").Replacement().Exists(),
		clitest.HelpFlagSpelling("--new").Exists(),
		clitest.HelpFlagGroupAt(0).Flag("--new").DoesNotExist(),
		clitest.HelpFlagSpelling("--private").DoesNotExist(),
		clitest.HelpFlagGroupAt(0).Flag("--private").DoesNotExist(),
	}
	clitest.RequireHelpPresentation(t, pages[0], expect...)

	mutated := pages[0]
	for id, node := range mutated.FlagSpellings {
		node.Spelling.Text = "--mutated"
		mutated.FlagSpellings[id] = node
	}
	for gi := range mutated.FlagGroups {
		for fi := range mutated.FlagGroups[gi].Flags {
			if len(mutated.FlagGroups[gi].Flags[fi].FlagSpellings) != 0 {
				mutated.FlagGroups[gi].Flags[fi].FlagSpellings[0] = cli.FlagSpellingID(999999)
			}
		}
	}
	output.Reset()
	runRequest := cli.RunRequest{
		Args:   []string{"--help"},
		Stdout: &output,
	}
	if err := app.Run(t.Context(), runRequest); err != nil {
		t.Fatalf("second Run(--help): %v", err)
	}
	if len(pages) != 2 {
		t.Fatalf("renderer pages after mutation = %d", len(pages))
	}
	clitest.RequireHelpPresentation(t, pages[1], expect...)
}

func TestHelpActionRowsPreserveExactOwnerPayloadAndDoNotConflateCrossFormReplacement(t *testing.T) {
	t.Parallel()
	var page cli.HelpPage
	definition := cli.Definition[struct{}]{
		Name:    "tool",
		Release: cli.Release.SemVer("2.0.0"),
		Help: cli.HelpConfig{
			Renderer: func(_ context.Context, got cli.HelpPage, _ cli.TextFormat) (string, error) {
				page = got
				return "help", nil
			},
			ReplaceEntries: func(entries *cli.HelpActionEntries) {
				oldFlag := entries.Long("assist").
					Description(cli.Description{
						Short: "assist",
					}).
					Release(cli.ReleaseLifecycle{
						DeprecatedIn: "2.0.0",
					})
				hiddenCommand := entries.Command("guide").Hidden()
				oldFlag.ReplacedBy(hiddenCommand)
				oldCommand := entries.Command("manual").
					Description(cli.Description{
						Short: "manual",
					}).
					Release(cli.ReleaseLifecycle{
						DeprecatedIn: "2.0.0",
					})
				hiddenFlag := entries.Long("manual-new").Hidden()
				oldCommand.ReplacedBy(hiddenFlag)
			},
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	assist := clitest.ResolveDeclaration(t, schema, clitest.RootCommand().ActionEntryAt(0))
	guide := clitest.ResolveDeclaration(t, schema, clitest.RootCommand().ActionEntryAt(1))
	manual := clitest.ResolveDeclaration(t, schema, clitest.RootCommand().ActionEntryAt(2))
	manualNew := clitest.ResolveDeclaration(t, schema, clitest.RootCommand().ActionEntryAt(3))
	schema.Require(t,
		assist.ReplacedBy(guide),
		manual.ReplacedBy(manualNew),
		guide.Hidden(),
		manualNew.Hidden(),
	)
	var output strings.Builder
	request := cli.RunRequest{
		Args:   []string{"--assist"},
		Stdout: &output,
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatalf("Run(--assist): %v", err)
	}
	clitest.RequireHelpPresentation(t, page,
		clitest.HelpFlagGroupAt(0).ActionFlag("--assist").Action(),
		clitest.HelpFlagGroupAt(0).ActionFlag("--assist").ActionEntry(assist),
		clitest.HelpFlagGroupAt(0).ActionFlag("--assist").SpellingCount(0),
		clitest.HelpFlagGroupAt(0).ActionFlag("--assist").ActionSpelling(cli.FlagSpelling{
			Kind:      cli.FlagSpellingLong,
			Text:      "--assist",
			ValueMode: cli.FlagValueModeNone,
		}),
		clitest.HelpFlagGroupAt(0).ActionFlag("--assist").Lifecycle(cli.LifecycleStateDeprecated),
		clitest.HelpFlagGroupAt(0).ActionFlag("--manual-new").DoesNotExist(),
		clitest.HelpCommandGroupAt(0).Command("manual").ActionEntry(manual),
		clitest.HelpCommandGroupAt(0).Command("manual").Lifecycle(cli.LifecycleStateDeprecated),
		clitest.HelpCommandGroupAt(0).Command("guide").DoesNotExist(),
		clitest.HelpFlagSpelling("--assist").DoesNotExist(),
		clitest.HelpFlagSpelling("--manual-new").DoesNotExist(),
	)
}

func TestHelpValueDomainNormalizationProjectsDescriptionHiddenCanonicalAndReplacementClosure(t *testing.T) {
	t.Parallel()
	type config = helpModeConfig
	var pages []cli.HelpPage
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Renderer: func(_ context.Context, got cli.HelpPage, _ cli.TextFormat) (string, error) {
				pages = append(pages, got)
				return "help", nil
			},
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(builder *cli.ValueDomainBuilder[string]) {
				canonical := builder.Value(
					"prod",
					"production",
				).Description("Production environment").Hidden()

				builder.Alias("p", canonical)
				reference := builder.Value("reference", "reference").Description("Reference environment")
				modern := builder.Value(
					"modern",
					"modern",
				).Description("Modern environment").Hidden()

				reference.ReplacedBy(modern)
				builder.Alias("secret", canonical).Hidden()
			})
			root.Flags.Value(&root.Config.Mode, domain).Long("mode")
		},
	}
	app := clitest.Compile(t, definition)
	domain := clitest.RootCommand().Flag("--mode").Value().Domain(cli.ValueDomainUseDestination)
	clitest.Schema(app).Require(t,
		domain.Entry("prod").Hidden(),
		domain.Entry("p").Canonical(domain.Entry("prod")),
		domain.Entry("reference").ReplacedBy(domain.Entry("modern")),
		domain.Entry("modern").Hidden(),
		domain.Entry("secret").Hidden(),
	)
	var output strings.Builder
	request := cli.RunRequest{
		Args:   []string{"--help"},
		Stdout: &output,
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatalf("Run(--help): %v", err)
	}
	if len(pages) != 1 {
		t.Fatalf("renderer pages = %d", len(pages))
	}
	expect := []clitest.HelpPresentationExpectation{
		clitest.HelpFlagGroupAt(0).Flag("--mode").ValueDomainEntryCount(cli.ValueDomainUseDestination, 2),
		clitest.HelpFlagGroupAt(0).Flag("--mode").ValueDomainEntryAt(cli.ValueDomainUseDestination, 0).Name("p"),
		clitest.HelpFlagGroupAt(0).
			Flag("--mode").
			ValueDomainEntryAt(cli.ValueDomainUseDestination, 1).
			Name("reference"),
		clitest.HelpValueDomainEntry("p").Description("Production environment"),
		clitest.HelpValueDomainEntry("p").Canonical().Name("prod"),
		clitest.HelpValueDomainEntry("prod").Exists(),
		clitest.HelpValueDomainEntry("reference").Description("Reference environment"),
		clitest.HelpValueDomainEntry("reference").Replacement().Name("modern"),
		clitest.HelpValueDomainEntry("modern").Exists(),
		clitest.HelpValueDomainEntry("secret").DoesNotExist(),
	}
	clitest.RequireHelpPresentation(t, pages[0], expect...)

	mutated := pages[0]
	for id, node := range mutated.ValueDomainEntries {
		node.Description = "mutated"
		mutated.ValueDomainEntries[id] = node
	}
	for gi := range mutated.FlagGroups {
		for fi := range mutated.FlagGroups[gi].Flags {
			for ui := range mutated.FlagGroups[gi].Flags[fi].ValueDomainUses {
				if len(mutated.FlagGroups[gi].Flags[fi].ValueDomainUses[ui].Entries) != 0 {
					mutated.FlagGroups[gi].Flags[fi].ValueDomainUses[ui].Entries[0] = cli.ValueDomainEntryID(999999)
				}
			}
		}
	}
	output.Reset()
	runRequest := cli.RunRequest{
		Args:   []string{"--help"},
		Stdout: &output,
	}
	if err := app.Run(t.Context(), runRequest); err != nil {
		t.Fatalf("second Run(--help): %v", err)
	}
	if len(pages) != 2 {
		t.Fatalf("renderer pages after mutation = %d", len(pages))
	}
	clitest.RequireHelpPresentation(t, pages[1], expect...)
}

func TestHelpActionFlagSubtreeInheritancePreservesExactActionOwnerAndInlineSyntax(t *testing.T) {
	t.Parallel()
	var page cli.HelpPage
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Help: cli.HelpConfig{
			Renderer: func(_ context.Context, got cli.HelpPage, _ cli.TextFormat) (string, error) {
				page = got
				return "help", nil
			},
			ReplaceEntries: func(entries *cli.HelpActionEntries) {
				entries.Long("assist").
					Placement(cli.FlagPlacementSubtree).
					Description(cli.Description{
						Short: "global help",
					})
			},
		},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			root.Subcommands.Command(cli.Command[struct{}]{
				Name: "child",
			})
		},
	}
	app := clitest.Compile(t, definition)
	schema := clitest.Schema(app)
	assist := clitest.ResolveDeclaration(t, schema, clitest.RootCommand().ActionEntryAt(0))
	schema.Require(t, assist.Exists())
	var output strings.Builder
	request := cli.RunRequest{
		Args:   []string{"child", "--assist"},
		Stdout: &output,
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatalf("Run(child --assist): %v", err)
	}
	row := clitest.HelpFlagGroupAt(0).ActionFlag("--assist")
	clitest.RequireHelpPresentation(t, page,
		clitest.HelpFlagGroupAt(0).Kind(cli.HelpGroupInherited),
		row.Action(),
		row.ActionEntry(assist),
		row.SpellingCount(0),
		row.ActionSpelling(cli.FlagSpelling{
			Kind:      cli.FlagSpellingLong,
			Text:      "--assist",
			ValueMode: cli.FlagValueModeNone,
		}),
		row.Placement(cli.FlagPlacementSubtree),
		clitest.HelpFlagSpelling("--assist").DoesNotExist(),
	)
}

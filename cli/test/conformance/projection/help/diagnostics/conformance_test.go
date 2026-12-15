package conformance

import (
	"context"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type helpNameItemsConfig struct {
	Name  string
	Items []string
}

type helpValueItemsConfig struct {
	Value string
	Items []string
}

type helpNameModeConfig struct {
	Name string
	Mode string
}

type helpSecretConfig struct {
	Secret string
}

type helpItemsPairConfig struct {
	Items []string
	Pair  string
}

type helpConfig struct{}

func TestInspectionProjectsAutomaticHelpRoutingAfterDefaultSelection(t *testing.T) {
	t.Parallel()
	type config = helpConfig
	definition := cli.Definition[config]{
		Name: "commandment",
		Help: cli.HelpConfig{
			WhenEmpty: true,
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.Command(cli.Command[config]{
				Name: "branch",
				Declare: func(branch *cli.CommandBuilder[config]) {
					branch.Subcommands.Command(cli.Command[config]{
						Name: "leaf",
						Run:  func(context.Context, *config) error { return nil },
					}).Default()
				},
			}).Default()
		},
	}
	whenEmptyApp, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile(WhenEmpty) error = %v", err)
	}
	result := clitest.Inspect(t.Context(), whenEmptyApp, cli.InspectionRequest{})
	result.Require(
		t,
		clitest.InspectionReady(),
		clitest.InvocationAction(cli.InvocationActionHelp).Selected(),
		clitest.InvocationAction(cli.InvocationActionHelp).Trigger(cli.InvocationActionTriggerEmpty),
		clitest.SelectionPathExactly(
			clitest.RootCommand(),
			clitest.Command("branch"),
			clitest.Command("branch", "leaf"),
		),
	)
	if t.Failed() {
		return
	}

	appDefinition := cli.Definition[config]{
		Name: "commandment",
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.Command(cli.Command[config]{
				Name: "branch",
				Declare: func(branch *cli.CommandBuilder[config]) {
					branch.Subcommands.Command(cli.Command[config]{
						Name: "leaf",
						Declare: func(leaf *cli.CommandBuilder[config]) {
							leaf.Subcommands.Command(cli.Command[config]{
								Name: "nested",
								Run:  func(context.Context, *config) error { return nil },
							})
						},
					}).Default()
				},
			}).Default()
		},
	}
	structuralApp, err := cli.Compile(appDefinition)
	if err != nil {
		t.Fatalf("Compile(structural) error = %v", err)
	}
	clitest.Inspect(t.Context(), structuralApp, cli.InspectionRequest{
		Args: []string{"branch"},
	}).Require(t,
		clitest.InspectionReady(),
		clitest.InvocationAction(cli.InvocationActionHelp).Selected(),
		clitest.InvocationAction(cli.InvocationActionHelp).Trigger(cli.InvocationActionTriggerStructural),
		clitest.SelectionPathExactly(clitest.RootCommand(), clitest.Command("branch"), clitest.Command("branch", "leaf")),
		clitest.Command("branch", "leaf").NotRunnable(),
	)
	if t.Failed() {
		return
	}

	disabledAppDefinition := cli.Definition[config]{
		Name: "commandment",
		Help: cli.HelpConfig{
			Disabled: true,
		},
	}
	disabledApp, err := cli.Compile(disabledAppDefinition)
	if err != nil {
		t.Fatalf("Compile(disabled Help) error = %v", err)
	}
	clitest.Inspect(t.Context(), disabledApp, cli.InspectionRequest{}).Require(t,
		clitest.InspectionReady(),
		clitest.InvocationAction(cli.InvocationActionRun).Selected(),
		clitest.InvocationAction(cli.InvocationActionRun).Trigger(cli.InvocationActionTriggerUnknown),
		clitest.SelectionPathExactly(clitest.RootCommand()),
	)
}

func TestFrameworkHelpPhrasesForLocaleUseSelectedLocale(t *testing.T) {
	t.Parallel()
	var page cli.HelpPage
	definition := cli.Definition[struct{}]{
		Name: "tool",
		Help: cli.HelpConfig{
			Renderer: func(_ context.Context, observed cli.HelpPage, _ cli.TextFormat) (string, error) {
				page = observed
				return "help", nil
			},
		},
	}
	app := clitest.Compile(t, definition)
	var output strings.Builder
	runRequest := cli.RunRequest{
		Args:   []string{"--help"},
		Locale: "en-US",
		Stdout: &output,
	}
	if err := app.Run(t.Context(), runRequest); err != nil {
		t.Fatal(err)
	}
	clitest.RequireHelpPresentation(t, page,
		clitest.EffectiveLocale("en-US"),
		clitest.HelpLabels(cli.HelpLabels{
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
		}),
	)
}

func TestHelpProjectionBuildsUsageAlternatives(t *testing.T) {
	t.Parallel()
	type config = helpNameItemsConfig
	var page cli.HelpPage
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Renderer: func(_ context.Context, got cli.HelpPage, _ cli.TextFormat) (string, error) {
				page = got
				return "help\n", nil
			},
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Name).Long("name")
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Literal("open")
				form.Strings(&form.Config.Items, "ITEM", cli.Count.ZeroOrMore())
			})
			root.Subcommands.Command(cli.Command[struct{}]{
				Name: "child",
			})
		},
		Run: func(context.Context, *config) error { return nil },
	}
	app := clitest.Compile(t, definition)
	var output strings.Builder
	request := cli.RunRequest{
		Args:   []string{"--help"},
		Stdout: &output,
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	if output.String() != "help\n" {
		t.Fatalf("help output = %q", output.String())
	}
	clitest.RequireHelpPresentation(t, page,
		clitest.HelpUsageExactly("tool [flags] open [ITEM...]", "tool [flags] [command]"),
	)
}

func TestHelpUsageRendersLiteralOptionalAndRepeatedTerms(t *testing.T) {
	t.Parallel()
	type config = helpValueItemsConfig
	var page cli.HelpPage
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Renderer: func(_ context.Context, got cli.HelpPage, _ cli.TextFormat) (string, error) {
				page = got
				return "help\n", nil
			},
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Literal("literal")
				form.String(&form.Config.Value, "").Optional()
				form.Strings(&form.Config.Items, "ITEM", cli.Count.OneOrMore())
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Args:   []string{"--help"},
		Stdout: &strings.Builder{},
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	clitest.RequireHelpPresentation(t, page,
		clitest.HelpUsageExactly("tool [flags] literal [VALUE] <ITEM...>"),
	)
}

func TestDefaultHelpRendersStructuredPresentation(t *testing.T) {
	t.Parallel()
	type config = helpNameModeConfig
	definition := cli.Definition[config]{
		Name: "tool",
		Description: cli.Description{
			Long: "Long description",
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Flags.String(&root.Config.Name).ValueName("NAME").Long("name")
			root.Flags.String(&root.Config.Mode).ValueName("MODE").Long("mode").ImplicitValue("auto")
			root.Subcommands.Command(cli.Command[struct{}]{
				Name: "child",
				Description: cli.Description{
					Long: "Long child description",
				},
			})
		},
	}
	app := clitest.Compile(t, definition)
	var output strings.Builder
	request := cli.RunRequest{
		Args:   []string{"--help"},
		Stdout: &output,
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	text := output.String()
	for _, want := range []string{"Long description", "Commands", "child", "Long child description", "Flags", "--name NAME", "--mode[=MODE]", "--help"} {
		if !strings.Contains(text, want) {
			t.Fatalf("default help missing %q:\n%s", want, text)
		}
	}
}

func TestDirectDefaultHelpDoesNotFabricateMissingLabels(t *testing.T) {
	t.Parallel()
	page := cli.HelpPage{
		ApplicationName: "tool",
		Usage:           []string{"tool"},
	}
	text, err := cli.DefaultHelp(cli.DefaultHelpConfig{})(t.Context(), page, cli.TextFormat{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(text, "Usage") || !strings.Contains(text, ":\n") {
		t.Fatalf("direct incomplete page fabricated a label: %q", text)
	}
}

func TestHelpProjectionPreservesExamplesSensitivityAndCommandKinds(t *testing.T) {
	t.Parallel()
	type config = helpSecretConfig
	runCalls := 0
	var page cli.HelpPage
	definition := cli.Definition[config]{
		Name: "tool",
		Examples: []cli.Example{{
			Description: "application example",
			CommandLine: "tool child",
		}},
		Run: func(context.Context, *config) error { runCalls++; return nil },
		Help: cli.HelpConfig{
			Renderer: func(_ context.Context, got cli.HelpPage, _ cli.TextFormat) (string, error) {
				page = got
				return "help\n", nil
			},
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.String(&form.Config.Secret, "SECRET").Sensitive()
			})
			root.Subcommands.Command(cli.Command[struct{}]{
				Name: "child",
				Examples: []cli.Example{{
					Description: "child example",
					CommandLine: "tool child",
				}},
				Declare: func(child *cli.CommandBuilder[struct{}]) {
					child.Shortcut(cli.CommandShortcut{
						Name: "quick",
						Description: cli.Description{
							Short: "quick child",
						},
						Args: []string{"grandchild"},
					})
					child.Subcommands.Command(cli.Command[struct{}]{
						Name: "grandchild",
					})
				},
			})
		},
	}
	app := clitest.Compile(t, definition)
	var output strings.Builder
	request := cli.RunRequest{
		Args:   []string{"--help"},
		Stdout: &output,
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	clitest.RequireHelpPresentation(t, page,
		clitest.HelpExamplesExactly(cli.Example{
			Description: "application example",
			CommandLine: "tool child",
		}),
		clitest.HelpArgumentFormAt(0).TermCount(1),
		clitest.HelpArgumentFormAt(0).TermAt(0).NotSensitive(),
		clitest.HelpCommand("child").HasSubcommands(),
		clitest.HelpCommand("quick").Kind(cli.HelpCommandShortcut),
	)
	if !page.ArgumentForms[0].Terms[0].SourceSensitive {
		t.Fatal("help argument term did not preserve source sensitivity")
	}

	page = cli.HelpPage{}
	output.Reset()
	runRequest := cli.RunRequest{
		Args:   []string{"help", "child"},
		Stdout: &output,
	}
	if err := app.Run(t.Context(), runRequest); err != nil {
		t.Fatal(err)
	}
	clitest.RequireHelpPresentation(t, page,
		clitest.HelpExamplesExactly(cli.Example{
			Description: "child example",
			CommandLine: "tool child",
		}),
	)
	if runCalls != 0 {
		t.Fatalf("help requests executed application handler %d times", runCalls)
	}
	schema := app.Schema()
	root := schema.Commands[schema.Root]
	if len(root.Examples) != 1 || root.Examples[0].Description != "application example" || root.Examples[0].CommandLine != "tool child" {
		t.Fatalf("static example changed: %#v", root.Examples)
	}
}

func TestHelpProjectionPreservesArgumentTermKinds(t *testing.T) {
	t.Parallel()
	type config = helpItemsPairConfig
	language := cli.TokenLanguage[string]{
		Name:   "pair",
		Count:  cli.Count.Exactly(2),
		Syntax: []string{"LEFT", "RIGHT"},
		Parse:  func(context.Context, []string) (string, error) { return "pair", nil },
		Format: func(string) []string { return []string{"left", "right"} },
	}
	var page cli.HelpPage
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Renderer: func(_ context.Context, got cli.HelpPage, _ cli.TextFormat) (string, error) {
				page = got
				return "help\n", nil
			},
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			pair := root.Values.String(&root.Config.Pair)
			root.Arguments.Form(func(form *cli.ArgumentFormBuilder[config]) {
				form.Strings(&form.Config.Items, "ITEM", cli.Count.OneOrMore())
				form.Tokens(pair, "PAIR", language)
			})
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Args:   []string{"--help"},
		Stdout: &strings.Builder{},
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	form := clitest.HelpArgumentFormAt(0)
	clitest.RequireHelpPresentation(t, page,
		form.TermCount(2),
		form.TermAt(0).Kind(cli.ArgumentTermSequence),
		form.TermAt(1).Kind(cli.ArgumentTermTokens),
		form.TermAt(1).TokenLanguageFragmentCount(2),
	)
}

func TestFrameworkTranslationsRemainSeparateFromApplicationLocalization(t *testing.T) {
	t.Parallel()
	definition := cli.Definition[struct{}]{
		Name: "alienctl",
		Description: cli.Description{
			Short: "Usage",
		},
		Localization: cli.Localization{
			DefaultLocale: "en",
			Bundles: []cli.TranslationBundle{{
				Locale: "fr",
				Translations: map[string]string{
					"Usage": "Application Usage",
				},
			}},
		},
		FrameworkTranslations: []cli.TranslationBundle{{
			Locale: "fr",
			Translations: map[string]string{
				"Usage": "Utilisation",
			},
		}},
	}
	app := clitest.Compile(t, definition)
	var output strings.Builder
	runRequest := cli.RunRequest{
		Args:   []string{"--help"},
		Stdout: &output,
		Locale: "fr",
	}
	if err := app.Run(t.Context(), runRequest); err != nil {
		t.Fatal(err)
	}
	text := output.String()
	if !strings.Contains(text, "Application Usage") || !strings.Contains(text, "Utilisation") {
		t.Fatalf("application/framework localization collision was not isolated:\n%s", text)
	}
	if got := app.Schema().Localization.DefaultLocale; got != "en" {
		t.Fatalf("schema application DefaultLocale = %q, want en", got)
	}
}

package conformance

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/creack/pty"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type helpProfileGateUnavailableInvisibleRemovedCurrentConfig struct {
	Profile     string
	Gate        string
	Unavailable string
	Invisible   string
	Removed     string
	Current     string
}

type helpModeUnusedVisibleUnrelatedConfig struct {
	Mode      string
	Unused    string
	Visible   string
	Unrelated string
}

type helpProfileSourceGateVisibleConfig struct {
	Profile string
	Source  string
	Gate    string
	Visible string
}

type helpModeVisibleConfig struct {
	Mode    string
	Visible string
}

type helpConfig struct{}

func TestRunHelpProjectsSelectedTargetWithoutBusinessExecution(t *testing.T) {
	t.Parallel()
	type config = helpConfig

	for _, test := range []struct {
		name string
		args []string
		path []string
	}{
		{
			name: "ordinary flag",
			args: []string{"--help"},
		},
		{
			name: "trailing command path",
			args: []string{"help", "child"},
			path: []string{"child"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			var output strings.Builder
			var pages []cli.HelpPage
			middlewareCalls := 0
			handlerCalls := 0
			noticeCalls := 0
			factSupplyCalls := 0
			source := &helpCountingSignalSource{}

			definition := cli.Definition[config]{
				Name:    "tool",
				Release: cli.Release.SemVer("2.0.0"),
				Help: cli.HelpConfig{
					Renderer: func(_ context.Context, page cli.HelpPage, _ cli.TextFormat) (string, error) {
						pages = append(pages, page)
						return "help\n", nil
					},
				},
				Declare: func(root *cli.CommandBuilder[config]) {
					registeredSignal := root.Signals.Source(source.Source()).Signal("counted")
					root.Signals.Policy(
						root.Signals.Match.On(registeredSignal).During(cli.SignalPhaseExecution).Each(),
						root.Signals.Action.Ignore(),
					)
					root.Advisory.Always(cli.Advisory{
						Code:     "must-not-deliver",
						Severity: cli.NoticeSeverityWarning,
						Message:  "must not deliver",
					})
					root.Subcommands.Command(cli.Command[config]{
						Name: "child",
						Middleware: []cli.Middleware[config]{
							func(ctx context.Context, _ *config, next cli.MiddlewareNext) error {
								middlewareCalls++
								return next(ctx)
							},
						},
						Run: func(context.Context, *config) error {
							handlerCalls++
							return nil
						},
					})
				},
				Middleware: []cli.Middleware[config]{
					func(ctx context.Context, _ *config, next cli.MiddlewareNext) error {
						middlewareCalls++
						return next(ctx)
					},
				},
				Run: func(context.Context, *config) error {
					handlerCalls++
					return nil
				},
			}
			app, err := cli.Compile(definition)
			if err != nil {
				t.Fatalf("Compile() error = %v", err)
			}
			referenceProof := clitest.Reference(app, cli.ReferenceOptions{})
			referenceProof.Require(t, clitest.RootCommand().Exists())

			runRequest := cli.RunRequest{
				Args:   test.args,
				Stdout: &output,
				Facts: []cli.FactProvider{cli.FactsFor[config](func(context.Context, *cli.FactSupply[config]) error {
					factSupplyCalls++
					return nil
				})},
				Notify: func(context.Context, cli.Notice) error {
					noticeCalls++
					return nil
				},
			}
			err = app.Run(t.Context(), runRequest)
			if err != nil {
				t.Fatalf("Run(%v) error = %v", test.args, err)
			}
			if output.String() != "help\n" || len(pages) != 1 {
				t.Fatalf("help output/pages = %q / %d", output.String(), len(pages))
			}
			page := pages[0]
			if strings.Join(page.SelectedPath, "/") != strings.Join(test.path, "/") {
				t.Fatalf("selected path = %#v, want %#v", page.SelectedPath, test.path)
			}
			if middlewareCalls != 0 || handlerCalls != 0 || noticeCalls != 0 {
				t.Fatalf(
					"Help entered business execution: middleware=%d handler=%d notices=%d",
					middlewareCalls,
					handlerCalls,
					noticeCalls,
				)
			}
			if source.open != 0 {
				t.Fatalf("Help entered signal runtime: open=%d", source.open)
			}
			if factSupplyCalls != 0 {
				t.Fatalf("static Help demanded unrelated Fact supply %d times", factSupplyCalls)
			}

			// The renderer owns a detached page. Mutation after rendering must not alter
			// the compiled application or a later independent Help operation.
			for groupIndex := range pages[0].CommandGroups {
				for commandIndex := range pages[0].CommandGroups[groupIndex].Commands {
					if pages[0].CommandGroups[groupIndex].Commands[commandIndex].Name == "child" {
						pages[0].CommandGroups[groupIndex].Commands[commandIndex].Name = "mutated"
					}
				}
			}
			output.Reset()
			request := cli.RunRequest{
				Args:   []string{"--help"},
				Stdout: &output,
			}
			if err := app.Run(t.Context(), request); err != nil {
				t.Fatalf("second Run(--help) error = %v", err)
			}
			names := helpTestCommandNames(pages[len(pages)-1])
			_, hasChild := names["child"]
			_, hasMutated := names["mutated"]
			if !hasChild || hasMutated {
				t.Fatalf("renderer mutation leaked across operations: %#v", pages[len(pages)-1].CommandGroups)
			}
		})
	}
}

func TestRunAutomaticHelpActivatesAfterCompleteDefaultSelectionChain(t *testing.T) {
	t.Parallel()
	type config = helpConfig
	var output strings.Builder
	var pages []cli.HelpPage
	handlerCalls := 0
	rootCalls := 0
	definition := cli.Definition[config]{
		Name: "tool",
		Run:  func(context.Context, *config) error { rootCalls++; return nil },
		Help: cli.HelpConfig{
			WhenEmpty: true,
			Renderer: func(_ context.Context, page cli.HelpPage, _ cli.TextFormat) (string, error) {
				pages = append(pages, page)
				return "automatic help\n", nil
			},
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.Command(cli.Command[config]{
				Name: "branch",
				Declare: func(branch *cli.CommandBuilder[config]) {
					branch.Subcommands.Command(cli.Command[config]{
						Name: "leaf",
						Run: func(context.Context, *config) error {
							handlerCalls++
							return nil
						},
					}).Default()
				},
			}).Default()
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	referenceProof := clitest.Reference(app, cli.ReferenceOptions{})
	referenceProof.Require(t, clitest.RootCommand().Exists())

	request := cli.RunRequest{
		Stdout: &output,
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatalf("Run(empty) error = %v", err)
	}
	if output.String() != "automatic help\n" || len(pages) != 1 {
		t.Fatalf("automatic Help output/pages = %q / %d", output.String(), len(pages))
	}
	if got := strings.Join(pages[0].SelectedPath, "/"); got != "branch/leaf" {
		t.Fatalf("automatic Help selected path = %q, want %q", got, "branch/leaf")
	}
	if handlerCalls != 0 || rootCalls != 0 {
		t.Fatalf("empty invocation entered business execution: selected handler=%d root handler=%d", handlerCalls, rootCalls)
	}

	output.Reset()
	runRequest := cli.RunRequest{
		Args:   []string{"branch", "leaf"},
		Stdout: &output,
	}
	if err := app.Run(t.Context(), runRequest); err != nil {
		t.Fatalf("Run(explicit runnable path) error = %v", err)
	}
	if len(pages) != 1 || output.Len() != 0 {
		t.Fatalf("WhenEmpty activated for non-empty runnable input: pages=%d output=%q", len(pages), output.String())
	}
	if handlerCalls != 1 || rootCalls != 0 {
		t.Fatalf("explicit runnable path handler calls = %d, root calls=%d, want 1/0", handlerCalls, rootCalls)
	}
}

func TestRunAutomaticStructuralHelpUsesFinalDefaultSelectedCommand(t *testing.T) {
	t.Parallel()
	type config = helpConfig
	var output strings.Builder
	var pages []cli.HelpPage
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Renderer: func(_ context.Context, page cli.HelpPage, _ cli.TextFormat) (string, error) {
				pages = append(pages, page)
				return "structural help\n", nil
			},
		},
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
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	referenceProof := clitest.Reference(app, cli.ReferenceOptions{})
	referenceProof.Require(t, clitest.RootCommand().Exists())

	for _, args := range [][]string{nil, {"branch"}} {
		output.Reset()
		before := len(pages)
		request := cli.RunRequest{
			Args:   args,
			Stdout: &output,
		}
		if err := app.Run(t.Context(), request); err != nil {
			t.Fatalf("Run(%v) error = %v", args, err)
		}
		if output.String() != "structural help\n" || len(pages) != before+1 {
			t.Fatalf("Run(%v) structural Help output/pages = %q / %d", args, output.String(), len(pages)-before)
		}
		if got := strings.Join(pages[len(pages)-1].SelectedPath, "/"); got != "branch/leaf" {
			t.Fatalf("Run(%v) selected path = %q, want %q", args, got, "branch/leaf")
		}
	}
}

func TestRunHelpProviderTargetAndImmediateNamespaceShareOperationSnapshot(t *testing.T) {
	t.Parallel()
	type config = helpConfig
	rootProviderCalls := 0
	immediateProviderCalls := 0
	descendantProviderCalls := 0
	var page cli.HelpPage
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Renderer: func(_ context.Context, observed cli.HelpPage, _ cli.TextFormat) (string, error) {
				page = observed
				return "provider help", nil
			},
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				rootProviderCalls++
				batch.Command(cli.Command[config]{
					Name: "remote",
					Declare: func(remote *cli.CommandBuilder[config]) {
						remote.Subcommands.HelpGroup("Remote commands", func(subcommands *cli.Subcommands[config]) {
							subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
								immediateProviderCalls++
								batch.Command(cli.Command[config]{
									Name: "leaf",
									Declare: func(leaf *cli.CommandBuilder[config]) {
										leaf.Subcommands.CommandsFrom(
											func(_ context.Context, batch *cli.CommandBatch[config]) error {
												descendantProviderCalls++
												batch.Command(cli.Command[config]{
													Name: "deep",
												})
												return nil
											},
										)
									},
								})
								return nil
							})
						})
					},
				})
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)

	expectHelp := func() {
		clitest.RequireHelpPresentation(t, page,
			clitest.HelpSelectedPathExactly("remote"),
			clitest.HelpCommandGroup("Remote commands").Kind(cli.HelpGroupDeclared),
			clitest.HelpCommandGroup("Remote commands").CommandCount(1),
			clitest.HelpCommandGroup("Remote commands").Command("leaf").Kind(cli.HelpCommandCanonical),
			clitest.HelpCommandGroup("Remote commands").Command("leaf").Origin(cli.DeclarationOriginProvider),
			clitest.HelpCommandGroup("Remote commands").Command("leaf").HasSubcommands(),
			clitest.HelpCommand("deep").DoesNotExist(),
		)
	}

	var output strings.Builder
	request := cli.RunRequest{
		Args:   []string{"help", "remote"},
		Stdout: &output,
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatalf("Run(help remote) error = %v", err)
	}
	expectHelp()
	if rootProviderCalls != 1 || immediateProviderCalls != 1 || descendantProviderCalls != 0 {
		t.Fatalf(
			"provider calls = root %d immediate %d descendant %d",
			rootProviderCalls,
			immediateProviderCalls,
			descendantProviderCalls,
		)
	}

	clitest.Inspect(t.Context(), app, cli.InspectionRequest{
		Args: []string{"remote"},
	}).Require(t,
		clitest.InspectionReady(),
		clitest.RootCommand().Command("remote").Selected(),
	)
	if rootProviderCalls != 2 || immediateProviderCalls != 2 || descendantProviderCalls != 0 {
		t.Fatalf(
			"Help/Inspection provider demand isolation = root %d immediate %d descendant %d",
			rootProviderCalls,
			immediateProviderCalls,
			descendantProviderCalls,
		)
	}

	output.Reset()
	runRequest := cli.RunRequest{
		Args:   []string{"help", "remote"},
		Stdout: &output,
	}
	if err := app.Run(t.Context(), runRequest); err != nil {
		t.Fatalf("second Run(help remote) error = %v", err)
	}
	expectHelp()
	if rootProviderCalls != 3 || immediateProviderCalls != 3 || descendantProviderCalls != 0 {
		t.Fatalf(
			"second Help provider demand = root %d immediate %d descendant %d",
			rootProviderCalls,
			immediateProviderCalls,
			descendantProviderCalls,
		)
	}
}

func TestRunHelpAppliesAvailabilityVisibilityLifecycleProfileAndLocale(t *testing.T) {
	t.Parallel()
	type config = helpProfileGateUnavailableInvisibleRemovedCurrentConfig
	runCalls := 0
	var page cli.HelpPage
	definition := cli.Definition[config]{
		Name: "tool",
		Description: cli.Description{
			Short: "tool short",
		},
		Release: cli.Release.Ordered("2", "1", "2"),
		Run:     func(context.Context, *config) error { runCalls++; return nil },
		Localization: cli.Localization{
			DefaultLocale: "en",
			Bundles: []cli.TranslationBundle{{
				Locale: "fr",
				Translations: cli.Translations{
					"tool short": "outil court",
				},
			}},
		},
		Help: cli.HelpConfig{
			Renderer: func(_ context.Context, observed cli.HelpPage, _ cli.TextFormat) (string, error) {
				page = observed
				return "help", nil
			},
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			profileDomain := cli.Value.Domain(cli.Value.Assign[string](), func(domain *cli.ValueDomainBuilder[string]) {
				domain.Value("prod", "prod")
				domain.Value("other", "other")
			})
			profile := root.Values.Value(&root.Config.Profile, profileDomain)
			root.Values.Default(profile, "prod")
			gate := root.Values.String(&root.Config.Gate)
			root.Values.Default(gate, "off")
			root.Flags.ValueFor(gate).Long("gate")

			unavailable := root.Flags.String(&root.Config.Unavailable)
			unavailable.Long("unavailable")
			unavailable.AvailableWhen(root.When.Equal(gate, "on"))
			invisible := root.Flags.String(&root.Config.Invisible)
			invisible.Long("invisible")
			invisible.VisibleWhen(root.When.Equal(gate, "on"))
			root.Flags.String(&root.Config.Removed).Release(cli.ReleaseLifecycle{
				RemovedIn: "2",
			}).Long("removed")
			root.Flags.String(&root.Config.Current).Long("current")

			root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
				cases.Case("prod", func(profile *cli.CommandBuilder[config]) {
					profile.Subcommands.Command(cli.Command[config]{
						Name: "prod-only",
					})
				})
				cases.Default(func(profile *cli.CommandBuilder[config]) {
					profile.Subcommands.Command(cli.Command[config]{
						Name: "default-only",
					})
				})
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	options := cli.ReferenceOptions{
		Locale: "fr",
	}
	referenceProof := clitest.Reference(app, options)
	referenceProof.Require(t, clitest.EffectiveLocale("fr"), clitest.RootCommand().Exists())
	var output strings.Builder
	runRequest := cli.RunRequest{
		Args:   []string{"--help"},
		Locale: "fr",
		Stdout: &output,
	}
	if err := app.Run(t.Context(), runRequest); err != nil {
		t.Fatalf("Run(--help) error = %v", err)
	}
	if page.Locale != "fr" || page.Description.Short != "outil court" ||
		page.LifecycleState != cli.LifecycleStateCurrent {
		t.Fatalf(
			"localized root page = locale %q description %#v lifecycle %v",
			page.Locale,
			page.Description,
			page.LifecycleState,
		)
	}
	commands := helpTestCommandNames(page)
	_, hasProdOnly := commands["prod-only"]
	_, hasDefaultOnly := commands["default-only"]
	if !hasProdOnly || hasDefaultOnly {
		t.Fatalf("profile command membership = %#v", commands)
	}
	flags := helpTestFlagNames(page)
	_, hasCurrent := flags["--current"]
	_, hasUnavailable := flags["--unavailable"]
	_, hasInvisible := flags["--invisible"]
	_, hasRemoved := flags["--removed"]
	if !hasCurrent || hasUnavailable || hasInvisible || hasRemoved || runCalls != 0 {
		t.Fatalf("gate-off help flags = %#v handler calls=%d", flags, runCalls)
	}
	// Both conditional flags become visible at gate=on; removed is independent.
	output.Reset()
	request := cli.RunRequest{Args: []string{"--gate", "on", "--help"}, Locale: "fr", Stdout: &output}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatalf("Run(--gate on --help): %v", err)
	}
	flags = helpTestFlagNames(page)
	_, hasUnavailable = flags["--unavailable"]
	_, hasInvisible = flags["--invisible"]
	_, hasRemoved = flags["--removed"]
	if !hasUnavailable || !hasInvisible || hasRemoved || runCalls != 0 {
		t.Fatalf("gate-on help flags = %#v handler calls=%d", flags, runCalls)
	}
	if err := app.Run(t.Context(), cli.RunRequest{Args: []string{"--invisible", "secret"}}); err != nil || runCalls != 1 {
		t.Fatalf("direct invisible-flag Run: err=%v handler calls=%d, want one", err, runCalls)
	}
	clitest.Inspect(t.Context(), app, cli.InspectionRequest{Args: []string{"--unavailable", "x"}}).Require(t,
		clitest.InspectionRejected(), clitest.FailsWith(clitest.Diagnostic(cli.DiagnosticUnavailableFlag).Present()),
	)
}

func TestRunHelpDemandsOnlyRequiredValuesDefaultsAndDomains(t *testing.T) {
	t.Parallel()
	type config = helpModeUnusedVisibleUnrelatedConfig
	runCalls := 0
	domainCalls := 0
	unusedDomainCalls := 0
	defaultCalls := 0
	unusedDefaultCalls := 0
	var page cli.HelpPage
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Renderer: func(_ context.Context, observed cli.HelpPage, _ cli.TextFormat) (string, error) {
				page = observed
				return "help", nil
			},
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			domain := root.Values.Domain(
				func(_ context.Context, _ *config, _ cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
					domainCalls++
					builder.Value("on", "enabled")
					return nil
				},
			)
			mode := root.Values.Value(&root.Config.Mode, domain)
			root.Values.ComputedDefault(
				mode,
				cli.Value.ComputedBy(func(context.Context, *config, cli.Dependencies) (string, error) {
					defaultCalls++
					return "enabled", nil
				}),
			)
			visible := root.Flags.String(&root.Config.Visible)
			visible.Long("visible")
			visible.VisibleWhen(root.When.Resolved(mode))

			unusedDomain := root.Values.Domain(
				func(_ context.Context, _ *config, _ cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
					unusedDomainCalls++
					builder.Value("unused", "unused-value")
					return nil
				},
			)
			unused := root.Values.Value(&root.Config.Unused, unusedDomain)
			root.Values.ComputedDefault(
				unused,
				cli.Value.ComputedBy(func(context.Context, *config, cli.Dependencies) (string, error) {
					unusedDefaultCalls++
					return "unused-value", nil
				}),
			)
			root.Flags.String(&root.Config.Unrelated).Long("unrelated")
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	referenceProof := clitest.Reference(app, cli.ReferenceOptions{})
	referenceProof.Require(t, clitest.RootCommand().Exists())
	var output strings.Builder
	request := cli.RunRequest{
		Args:   []string{"--help"},
		Stdout: &output,
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatalf("Run(--help) error = %v", err)
	}
	if domainCalls != 1 || defaultCalls != 1 || unusedDomainCalls != 0 || unusedDefaultCalls != 0 {
		t.Fatalf(
			"bounded callbacks = domain %d default %d unused-domain %d unused-default %d",
			domainCalls,
			defaultCalls,
			unusedDomainCalls,
			unusedDefaultCalls,
		)
	}
	flags := helpTestFlagNames(page)
	_, hasVisible := flags["--visible"]
	_, hasUnrelated := flags["--unrelated"]
	if !hasVisible || !hasUnrelated || runCalls != 0 {
		t.Fatalf("help flags = %#v handler calls=%d, want zero", flags, runCalls)
	}
}

func TestRunHelpDoesNotDemandDependenciesOfInactiveProfileProducer(t *testing.T) {
	t.Parallel()
	type config = helpProfileSourceGateVisibleConfig
	var page cli.HelpPage
	sourceDomainCalls := 0
	inactiveDefaultCalls := 0
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Renderer: func(_ context.Context, observed cli.HelpPage, _ cli.TextFormat) (string, error) {
				page = observed
				return "help", nil
			},
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			profileDomain := cli.Value.Domain(cli.Value.Assign[string](), func(domain *cli.ValueDomainBuilder[string]) {
				domain.Value("prod", "prod")
				domain.Value("other", "other")
			})
			profile := root.Values.Value(&root.Config.Profile, profileDomain)
			root.Values.Default(profile, "prod")

			sourceDomain := root.Values.Domain(
				func(_ context.Context, _ *config, _ cli.Dependencies, builder *cli.ValueDomainBuilder[string]) error {
					sourceDomainCalls++
					builder.Value("source", "source")
					return nil
				},
			)
			source := root.Values.Value(&root.Config.Source, sourceDomain)
			gate := root.Values.String(&root.Config.Gate)
			visible := root.Flags.String(&root.Config.Visible)
			visible.Long("visible")
			visible.VisibleWhen(root.When.Equal(gate, "on"))

			root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[config, string]) {
				cases.Case("prod", func(active *cli.CommandBuilder[config]) {
					active.Values.Default(gate, "on")
				})
				cases.Default(func(inactive *cli.CommandBuilder[config]) {
					inactive.Values.ComputedDefault(
						gate,
						cli.Value.ComputedBy(func(context.Context, *config, cli.Dependencies) (string, error) {
							inactiveDefaultCalls++
							return "on", nil
						}).From(source),
					)
				})
			})
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	referenceProof := clitest.Reference(app, cli.ReferenceOptions{})
	referenceProof.Require(t, clitest.RootCommand().Exists())
	var output strings.Builder
	request := cli.RunRequest{
		Args:   []string{"--help"},
		Stdout: &output,
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatalf("Run(--help) error = %v", err)
	}
	if sourceDomainCalls != 0 || inactiveDefaultCalls != 0 {
		t.Fatalf(
			"inactive profile demanded source/domain: source-domain=%d inactive-default=%d",
			sourceDomainCalls,
			inactiveDefaultCalls,
		)
	}
	flags := helpTestFlagNames(page)
	if _, ok := flags["--visible"]; !ok {
		t.Fatalf("active-profile visibility dependency was not resolved: %#v", page.FlagGroups)
	}
}

func TestRunHelpRequiredMaterializationFailureSkipsRenderer(t *testing.T) {
	t.Parallel()
	type config = helpModeVisibleConfig
	failure := errors.New("domain unavailable")
	domainCalls := 0
	rendererCalls := 0
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Renderer: func(_ context.Context, _ cli.HelpPage, _ cli.TextFormat) (string, error) {
				rendererCalls++
				return "must not render", nil
			},
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			domain := root.Values.Domain(
				func(context.Context, *config, cli.Dependencies, *cli.ValueDomainBuilder[string]) error {
					domainCalls++
					return failure
				},
			)
			mode := root.Values.Value(&root.Config.Mode, domain)
			visible := root.Flags.String(&root.Config.Visible)
			visible.Long("visible")
			visible.VisibleWhen(root.When.Resolved(mode))
		},
	}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatalf("Compile() error = %v", err)
	}
	referenceProof := clitest.Reference(app, cli.ReferenceOptions{})
	referenceProof.Require(t, clitest.RootCommand().Exists())
	var output strings.Builder
	request := cli.RunRequest{
		Args:   []string{"--help"},
		Stdout: &output,
	}
	got := app.Run(t.Context(), request)
	if got == nil || !errors.Is(got, failure) {
		t.Fatalf("Run(--help) error = %v, want cause %v", got, failure)
	}
	if domainCalls != 1 || rendererCalls != 0 || output.Len() != 0 {
		t.Fatalf("failure boundary = domain %d renderer %d output %q", domainCalls, rendererCalls, output.String())
	}
}

type failingHelpWriter struct{ err error }

func TestRunHelpRendererAndOutputFailuresPreserveIsolation(t *testing.T) {
	t.Parallel()
	type config = helpConfig
	t.Run("renderer", func(t *testing.T) {
		t.Parallel()
		renderErr := errors.New("renderer failed")
		handlerCalls := 0
		definition := cli.Definition[config]{
			Name: "tool",
			ShellCompletion: cli.ShellCompletion{
				Disabled: true,
			},
			Help: cli.HelpConfig{
				Renderer: func(_ context.Context, page cli.HelpPage, _ cli.TextFormat) (string, error) {
					if page.ApplicationName != "tool" || len(page.Usage) == 0 {
						t.Fatalf("renderer received incomplete page: %#v", page)
					}
					return "", renderErr
				},
			},
			Run: func(context.Context, *config) error {
				handlerCalls++
				return nil
			},
		}
		app, err := cli.Compile(definition)
		if err != nil {
			t.Fatalf("Compile() error = %v", err)
		}
		referenceProof := clitest.Reference(app, cli.ReferenceOptions{})
		referenceProof.Require(t, clitest.CommandsExactly(clitest.RootCommand()))
		request := cli.RunRequest{
			Args:   []string{"--help"},
			Stdout: &strings.Builder{},
		}
		got := app.Run(t.Context(), request)
		if got == nil || !errors.Is(got, renderErr) {
			t.Fatalf("Run(renderer failure) = %v", got)
		}
		report := cli.Diagnostics(got)
		if len(report.Diagnostics) != 1 || report.Diagnostics[0].Code != cli.DiagnosticHelpRenderingFailure ||
			handlerCalls != 0 {
			t.Fatalf("renderer failure diagnostics/handler = %#v / %d", report, handlerCalls)
		}
	})

	t.Run("output", func(t *testing.T) {
		t.Parallel()
		writeErr := errors.New("write failed")
		renderCalls := 0
		handlerCalls := 0
		definition := cli.Definition[config]{
			Name: "tool",
			ShellCompletion: cli.ShellCompletion{
				Disabled: true,
			},
			Help: cli.HelpConfig{
				Renderer: func(_ context.Context, page cli.HelpPage, _ cli.TextFormat) (string, error) {
					renderCalls++
					if page.ApplicationName != "tool" || len(page.Usage) == 0 {
						t.Fatalf("renderer received incomplete page: %#v", page)
					}
					return "complete page", nil
				},
			},
			Run: func(context.Context, *config) error {
				handlerCalls++
				return nil
			},
		}
		app, err := cli.Compile(definition)
		if err != nil {
			t.Fatalf("Compile() error = %v", err)
		}
		request := cli.RunRequest{
			Args: []string{"--help"},
			Stdout: failingHelpWriter{
				err: writeErr,
			},
		}
		got := app.Run(t.Context(), request)
		if got == nil || !errors.Is(got, writeErr) {
			t.Fatalf("Run(output failure) = %v", got)
		}
		report := cli.Diagnostics(got)
		if len(report.Diagnostics) != 1 || report.Diagnostics[0].Code != cli.DiagnosticOutputWriteFailure ||
			renderCalls != 1 ||
			handlerCalls != 0 {
			t.Fatalf("output failure diagnostics/render/handler = %#v / %d / %d", report, renderCalls, handlerCalls)
		}
	})
}

func helpTestCommandNames(page cli.HelpPage) map[string]struct{} {
	result := make(map[string]struct{})
	for _, group := range page.CommandGroups {
		for _, command := range group.Commands {
			result[command.Name] = struct{}{}
		}
	}
	return result
}

func helpTestFlagNames(page cli.HelpPage) map[string]struct{} {
	result := make(map[string]struct{})
	for _, group := range page.FlagGroups {
		for _, flag := range group.Flags {
			if flag.ActionEntry != 0 {
				result[flag.ActionSpelling.Text] = struct{}{}
				continue
			}
			for _, id := range flag.FlagSpellings {
				result[page.FlagSpellings[id].Spelling.Text] = struct{}{}
			}
		}
	}
	return result
}

type helpCountingSignalSource struct {
	open int
}

func (source *helpCountingSignalSource) Source() cli.SignalSource[string] {
	signalSource := cli.SignalSource[string]{
		Signals: []cli.SignalDescriptor[string]{{
			Signal:   "counted",
			Fidelity: cli.SignalSourceDeliveryFidelityExact,
		}},
		Open: func(_ context.Context) (cli.SignalStream[string], error) {
			source.open++
			stream := cli.SignalStream[string]{
				Receive: func(ctx context.Context) (cli.SignalNotification[string], error) {
					<-ctx.Done()
					return cli.SignalNotification[string]{}, ctx.Err()
				},
			}
			return stream, nil
		},
	}
	return signalSource
}

func (writer failingHelpWriter) Write([]byte) (int, error) { return 0, writer.err }

func TestTextFormatForWriterReprobesTerminalAndHonorsStyleControls(t *testing.T) {
	t.Setenv("TERM", "xterm")
	t.Setenv("NO_COLOR", "")
	var received []cli.TextFormat
	definition := cli.Definition[struct{}]{Name: "alienctl", Help: cli.HelpConfig{Renderer: func(_ context.Context, _ cli.HelpPage, format cli.TextFormat) (string, error) {
		received = append(received, format)
		return "visible help\n", nil
	}}}
	app, err := cli.Compile(definition)
	if err != nil {
		t.Fatal(err)
	}
	run := func(writer *strings.Builder) {
		t.Helper()
		request := cli.RunRequest{
			Args:   []string{"--help"},
			Stdout: writer,
		}
		if err := app.Run(t.Context(), request); err != nil {
			t.Fatal(err)
		}
	}
	var output strings.Builder
	run(&output)
	if len(received) != 1 || received[0] != (cli.TextFormat{
		Width: 80,
	}) {
		t.Fatalf("nonterminal format=%#v", received)
	}
	master, slave, err := pty.Open()
	if err != nil {
		t.Skipf("PTY unavailable: %v", err)
	}
	t.Cleanup(func() { _ = master.Close(); _ = slave.Close() })
	if err := pty.Setsize(slave, &pty.Winsize{
		Cols: 200,
		Rows: 24,
	}); err != nil {
		t.Skipf("PTY size unavailable: %v", err)
	}
	invoke := func() {
		t.Helper()
		request := cli.RunRequest{
			Args:   []string{"--help"},
			Stdout: slave,
		}
		if err := app.Run(t.Context(), request); err != nil {
			t.Fatal(err)
		}
	}
	invoke()
	if got := received[len(received)-1]; got != (cli.TextFormat{
		Width: 120,
		ANSI:  true,
	}) {
		t.Fatalf("terminal capped format=%#v", got)
	}
	if err := pty.Setsize(slave, &pty.Winsize{
		Cols: 44,
		Rows: 24,
	}); err != nil {
		t.Fatal(err)
	}
	invoke()
	if got := received[len(received)-1]; got != (cli.TextFormat{
		Width: 44,
		ANSI:  true,
	}) {
		t.Fatalf("terminal resized format=%#v", got)
	}
	t.Setenv("NO_COLOR", "1")
	invoke()
	if got := received[len(received)-1]; got.ANSI || got.Width != 44 {
		t.Fatalf("NO_COLOR format=%#v", got)
	}
	t.Setenv("NO_COLOR", "")
	t.Setenv("TERM", "dumb")
	invoke()
	if got := received[len(received)-1]; got.ANSI || got.Width != 44 {
		t.Fatalf("TERM=dumb format=%#v", got)
	}
}

func TestShortShadowHelpRetainsUnshadowedSpellings(t *testing.T) {
	t.Parallel()

	type rootConfig struct{ Verbosity int }
	type childConfig struct{ Verbose bool }
	var page cli.HelpPage
	capture := func(_ context.Context, observed cli.HelpPage, _ cli.TextFormat) (string, error) {
		page = observed
		return "help", nil
	}
	status := cli.Command[childConfig]{
		Name: "status",
		Declare: func(cb *cli.CommandBuilder[childConfig]) {
			cb.Flags.Bool(&cb.Config.Verbose).Placement(cli.FlagPlacementCommand).
				Description("Display user details").Short('v').FixedValue(true).ShadowInherited()
		},
	}
	definition := cli.Definition[rootConfig]{
		Name: "tool",
		Help: cli.HelpConfig{Renderer: capture},
		Declare: func(cb *cli.CommandBuilder[rootConfig]) {
			flag := cb.Flags.Int(&cb.Config.Verbosity).Placement(cli.FlagPlacementSubtree).Description("Logging verbosity")
			flag.Long("verbosity")
			flag.Short('v')
			cb.Subcommands.Command(status)
		},
	}
	app := clitest.Compile(t, definition)
	var output strings.Builder
	root := cli.RunRequest{Args: []string{"--help"}, Stdout: &output}
	if err := app.Run(t.Context(), root); err != nil {
		t.Fatalf("root Help: %v", err)
	}
	clitest.RequireHelpPresentation(t, page,
		clitest.HelpFlagGroup("Flags").Flag("-v").Description("Logging verbosity"),
		clitest.HelpFlagGroup("Flags").Flag("-v").SpellingCount(2),
		clitest.HelpFlagSpelling("-v").Exists(),
	)
	page = cli.HelpPage{}
	local := cli.RunRequest{Args: []string{"status", "--help"}, Stdout: &output}
	if err := app.Run(t.Context(), local); err != nil {
		t.Fatalf("status Help: %v", err)
	}
	clitest.RequireHelpPresentation(t, page,
		clitest.HelpSelectedPathExactly("status"),
		clitest.HelpFlagGroup("Flags").Flag("-v").Description("Display user details"),
		clitest.HelpFlagGroup("Flags").Flag("-v").SpellingCount(1),
		clitest.HelpFlagGroup("Global flags").Flag("--verbosity").Description("Logging verbosity"),
		clitest.HelpFlagGroup("Global flags").Flag("--verbosity").SpellingCount(1),
		clitest.HelpFlagSpelling("-v").Exists(),
	)
}

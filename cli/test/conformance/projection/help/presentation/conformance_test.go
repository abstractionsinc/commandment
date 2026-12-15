package conformance

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type authoringHelpGroupVerboseConfig struct{ Verbose bool }

func declareAuthoringHelpGroupFixture(root *cli.CommandBuilder[authoringHelpGroupVerboseConfig]) {
	root.Flags.HelpGroup(
		"Options",
		func(flags *cli.Flags[authoringHelpGroupVerboseConfig]) {
			flags.Bool(&root.Config.Verbose).Long("verbose")
		},
	).OrderByName()
	root.Subcommands.HelpGroup("Commands", func(subcommands *cli.Subcommands[authoringHelpGroupVerboseConfig]) {
		subcommands.Command(cli.Command[struct{}]{
			Name: "child",
		})
	}).OrderByName()
}

func TestHelpGroupOptionPreservesAuthoringSemantics(t *testing.T) {
	t.Parallel()
	type config = authoringHelpGroupVerboseConfig
	definition := cli.Definition[config]{
		Name:    "tool",
		Declare: declareAuthoringHelpGroupFixture,
	}
	app := clitest.Compile(t, definition)
	clitest.Schema(app).
		Require(t, clitest.RootCommand().HelpFlagGroup("Options").Kind(cli.HelpGroupDeclared), clitest.RootCommand().HelpCommandGroup("Commands").Kind(cli.HelpGroupDeclared))
}

type alienctlHelpConfig struct {
	Verbose bool
}

type alienctlAbductConfig struct {
	Target  string
	Mode    string
	Profile string
	Secret  string
}

func alienctlHelpDefinition(explicit bool) cli.Definition[alienctlHelpConfig] {
	definition := cli.Definition[alienctlHelpConfig]{
		Name: "alienctl",
		Description: cli.Description{
			Long: "Coordinate peaceful first-contact field operations.",
		},
		Release: cli.Release.Ordered("2", "1", "2"),
		Examples: []cli.Example{{
			Description: "Inspect the available field operations.",
			CommandLine: "alienctl help abduct",
		}},
		Declare: func(root *cli.CommandBuilder[alienctlHelpConfig]) {
			root.Flags.Bool(&root.Config.Verbose).Description("Show operational detail.").Placement(cli.FlagPlacementSubtree).
				Long("verbose")

			root.Subcommands.HelpGroup("Field operations", func(commands *cli.Subcommands[alienctlHelpConfig]) {
				commands.Command(cli.Command[alienctlAbductConfig]{
					Name:    "abduct",
					Aliases: cli.Aliases("extract"),
					Description: cli.Description{
						Long: "Acquire one specimen using a declared extraction method.",
					},
					Examples: []cli.Example{{
						Description: "Use a tractor beam for specimen ZQ-17.",
						CommandLine: "alienctl abduct ZQ-17 --mode=tractor",
					}},
					Declare: func(command *cli.CommandBuilder[alienctlAbductConfig]) {
						modeDomain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) {
							tractor := values.Value(
								"tractor",
								"tractor",
							).Description("Use the tractor beam.")

							legacy := values.Value("teleport", "teleport").Description("Use the legacy transporter.").
								Release(cli.ReleaseLifecycle{
									DeprecatedIn: "2",
									Reason:       "transporter extraction is being retired",
								})
							warp := values.Value(
								"warp",
								"warp",
							).Description("Use a controlled warp corridor.")

							legacy.ReplacedBy(warp)
							values.Alias("beam", tractor)
							values.Value("classified", "classified").Hidden()
						})
						mode := command.Values.Value(&command.Config.Mode, modeDomain)
						method := command.Flags.ValueFor(
							mode,
						).ValueName("MODE").Description("Select the extraction method.").Required()

						old := method.Long("method").Release(cli.ReleaseLifecycle{
							DeprecatedIn: "2",
							Reason:       "use the neutral mode spelling",
						})
						current := method.Long("mode")
						old.ReplacedBy(current)
						method.Long("tractor").FixedValue("tractor")

						command.Flags.String(&command.Config.Profile).ValueName("PROFILE").Description("Select an observation profile.").
							Long("profile").
							ImplicitValue("standard")
						command.Flags.String(&command.Config.Secret).ValueName("TOKEN").Description("Authenticate the field link.").
							Long("token").
							ImplicitValue("classified", cli.Source.Sensitive()).
							Sensitive()
						command.Arguments.Form(func(form *cli.ArgumentFormBuilder[alienctlAbductConfig]) {
							form.String(&form.Config.Target, "TARGET").Description("Specimen identifier.")
						})
						command.Shortcut(cli.CommandShortcut{
							Name: "sample",
							Description: cli.Description{
								Short: "Acquire the standard sample specimen.",
							},
							Args: []string{"ZQ-17", "--mode=tractor"},
						})
					},
					Run: func(context.Context, *alienctlAbductConfig) error { return nil },
				})
			})
		},
	}
	if explicit {
		definition.Help = cli.HelpConfig{
			Renderer: cli.DefaultHelp(cli.DefaultHelpConfig{}),
		}
	}
	return definition
}

func TestDefaultHelpAlienctlZeroConfigurationMatchesExplicitFactory(t *testing.T) {
	t.Parallel()
	zero := clitest.Compile(t, alienctlHelpDefinition(false))
	explicit := clitest.Compile(t, alienctlHelpDefinition(true))
	var zeroOutput strings.Builder
	request := cli.RunRequest{
		Args:   []string{"--help"},
		Stdout: &zeroOutput,
	}
	if err := zero.Run(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	var explicitOutput strings.Builder
	runRequest := cli.RunRequest{
		Args:   []string{"--help"},
		Stdout: &explicitOutput,
	}
	if err := explicit.Run(t.Context(), runRequest); err != nil {
		t.Fatal(err)
	}
	if zeroOutput.String() != explicitOutput.String() {
		t.Fatalf(
			"zero HelpAction and explicit DefaultHelp diverged:\nzero:\n%s\nexplicit:\n%s",
			zeroOutput.String(),
			explicitOutput.String(),
		)
	}
}

func TestStandardHelpFlagsRemainAvailableAfterNestedCommandSelection(t *testing.T) {
	t.Parallel()
	var page cli.HelpPage
	definition := cli.Definition[struct{}]{
		Name: "alienctl",
		Help: cli.HelpConfig{
			Renderer: func(_ context.Context, observed cli.HelpPage, _ cli.TextFormat) (string, error) {
				page = observed
				return "help", nil
			},
		},
		Declare: func(root *cli.CommandBuilder[struct{}]) {
			fleet := cli.Command[struct{}]{
				Name: "fleet",
				Declare: func(fleet *cli.CommandBuilder[struct{}]) {
					launch := cli.Command[struct{}]{
						Name: "launch",
					}
					fleet.Subcommands.Command(launch)
				},
			}
			root.Subcommands.Command(fleet)
		},
	}
	app := clitest.Compile(t, definition)

	tests := []struct {
		name string
		args []string
		path []string
	}{
		{
			name: "long nested",
			args: []string{"fleet", "--help"},
			path: []string{"fleet"},
		},
		{
			name: "short nested",
			args: []string{"fleet", "-h"},
			path: []string{"fleet"},
		},
		{
			name: "long deep",
			args: []string{"fleet", "launch", "--help"},
			path: []string{"fleet", "launch"},
		},
		{
			name: "short deep",
			args: []string{"fleet", "launch", "-h"},
			path: []string{"fleet", "launch"},
		},
	}
	for _, test := range tests {
		page = cli.HelpPage{}
		var output strings.Builder
		request := cli.RunRequest{
			Args:   test.args,
			Stdout: &output,
		}
		if err := app.Run(t.Context(), request); err != nil {
			t.Fatalf("%s: Run(%v): %v", test.name, test.args, err)
		}
		clitest.RequireHelpPresentation(t, page, clitest.HelpSelectedPathExactly(test.path...))
	}

	help := clitest.RootCommand().ActionEntries(cli.InvocationActionHelp)
	clitest.Schema(app).Require(t,
		help.Long("--help").Placement(cli.FlagPlacementSubtree),
		help.Short('h').Placement(cli.FlagPlacementSubtree),
	)
}

func TestDefaultHelpAlienctlRichCommandFormation(t *testing.T) {
	t.Parallel()
	app := clitest.Compile(t, alienctlHelpDefinition(false))
	var root strings.Builder
	request := cli.RunRequest{
		Args:   []string{"--help"},
		Stdout: &root,
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Coordinate peaceful first-contact field operations.",
		"Usage",
		"Field operations",
		"abduct",
		"extract",
		"[alias]",
		"sample",
		"[shortcut]",
		"help",
		"Show help.",
		"Examples",
		"alienctl help abduct",
	} {
		if !strings.Contains(root.String(), want) {
			t.Fatalf("root Help missing %q:\n%s", want, root.String())
		}
	}

	var command strings.Builder
	runRequest := cli.RunRequest{
		Args:   []string{"help", "abduct"},
		Stdout: &command,
	}
	if err := app.Run(t.Context(), runRequest); err != nil {
		t.Fatal(err)
	}
	text := command.String()
	for _, want := range []string{
		"Acquire one specimen using a declared extraction method.",
		"alienctl abduct [flags] <TARGET>",
		"Arguments",
		"<TARGET>",
		"Specimen identifier.",
		"--method MODE",
		"--method=MODE",
		"deprecated 2: use the neutral mode spelling",
		"use --mode",
		"--mode MODE",
		"--mode=MODE",
		"--tractor",
		"Fixed value for --tractor: tractor",
		"[required]",
		"MODE:",
		"tractor - Use the tractor beam.",
		"teleport - Use the legacy transporter.",
		"[deprecated 2: transporter extraction is being retired; use warp]",
		"warp - Use a controlled warp corridor.",
		"beam (alias for tractor)",
		"--profile[=PROFILE]",
		"Implicit value for --profile: standard",
		"Global flags",
		"--verbose",
		"Examples",
		"alienctl abduct ZQ-17 --mode=tractor",
	} {
		if !strings.Contains(text, want) {
			t.Fatalf("command Help missing %q:\n%s", want, text)
		}
	}
	for _, forbidden := range []string{"classified", "Fixed value for --verbose: true"} {
		if strings.Contains(text, forbidden) {
			t.Fatalf("command Help leaked/noised %q:\n%s", forbidden, text)
		}
	}
}

func TestDefaultHelpAlienctlUsesCompactAndExpandedFiniteDomainLayouts(t *testing.T) {
	t.Parallel()
	const (
		orbit cli.ValueDomainEntryID = iota + 1
		land
		flyby
		drift
		station
		modeSpelling cli.FlagSpellingID = 1
	)
	page := cli.HelpPage{
		ApplicationName: "alienctl",
		Usage:           []string{"alienctl [flags]"},
		FlagGroups: []cli.HelpFlagGroup{{
			Flags: []cli.HelpFlag{{
				FlagSpellings: []cli.FlagSpellingID{modeSpelling},
				ValueName:     "MODE",
				ValueDomainUses: []cli.HelpValueDomainUse{{
					Kind:    cli.ValueDomainUseDestination,
					Entries: []cli.ValueDomainEntryID{orbit, land, flyby},
				}},
			}},
		}},
		FlagSpellings: map[cli.FlagSpellingID]cli.HelpFlagSpelling{
			modeSpelling: {
				ID: modeSpelling,
				Spelling: cli.FlagSpelling{
					Kind:      cli.FlagSpellingLong,
					Text:      "--mode",
					ValueMode: cli.FlagValueModeRequired,
				},
			},
		},
		ValueDomainEntries: map[cli.ValueDomainEntryID]cli.HelpValueDomainEntry{
			orbit: {
				ID:   orbit,
				Kind: cli.ValueDomainEntryCanonical,
				Name: "orbit",
			},
			land: {
				ID:   land,
				Kind: cli.ValueDomainEntryCanonical,
				Name: "land",
			},
			flyby: {
				ID:   flyby,
				Kind: cli.ValueDomainEntryCanonical,
				Name: "flyby",
			},
			drift: {
				ID:   drift,
				Kind: cli.ValueDomainEntryCanonical,
				Name: "drift",
			},
			station: {
				ID:   station,
				Kind: cli.ValueDomainEntryCanonical,
				Name: "station",
			},
		},
	}
	text, err := cli.DefaultHelp(cli.DefaultHelpConfig{})(t.Context(), page, cli.TextFormat{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "MODE: orbit, land, flyby") {
		t.Fatalf("simple finite domain did not remain compact:\n%s", text)
	}

	page.FlagGroups[0].Flags[0].ValueDomainUses[0].Entries = []cli.ValueDomainEntryID{
		orbit, land, flyby, drift, station,
	}
	text, err = cli.DefaultHelp(cli.DefaultHelpConfig{})(t.Context(), page, cli.TextFormat{})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(text, "MODE:\n") {
		t.Fatalf("large finite domain did not expand:\n%s", text)
	}
	if strings.Contains(text, "MODE: orbit, land, flyby, drift, station") {
		t.Fatalf("large finite domain remained inline:\n%s", text)
	}
}

func TestDefaultHelpAlienctlShortcutLookupResolvesCanonicalTarget(t *testing.T) {
	t.Parallel()
	app := clitest.Compile(t, alienctlHelpDefinition(false))

	var canonical strings.Builder
	canonicalRequest := cli.RunRequest{
		Args:   []string{"help", "abduct"},
		Stdout: &canonical,
	}
	if err := app.Run(t.Context(), canonicalRequest); err != nil {
		t.Fatalf("Run(help abduct) error = %v", err)
	}
	if canonical.Len() == 0 {
		t.Fatal("canonical help produced no bytes; equal empty shortcut pages are not proof")
	}

	for _, args := range [][]string{
		{"help", "extract"},
		{"help", "sample"},
		{"extract", "--help"},
		{"sample", "--help"},
	} {
		var output strings.Builder
		request := cli.RunRequest{
			Args:   args,
			Stdout: &output,
		}
		if err := app.Run(t.Context(), request); err != nil {
			t.Fatalf("Run(%s) error = %v", strings.Join(args, " "), err)
		}
		if output.String() != canonical.String() {
			t.Fatalf("%s did not resolve canonical target Help:\n%s", strings.Join(args, " "), output.String())
		}
	}
}

func TestRunHelpProviderShortcutResolvesCanonicalTargetWithoutShortcutInput(t *testing.T) {
	t.Parallel()
	type config struct{}

	providerCalls := 0
	var page cli.HelpPage
	definition := cli.Definition[config]{
		Name: "tool",
		Help: cli.HelpConfig{
			Renderer: func(_ context.Context, observed cli.HelpPage, _ cli.TextFormat) (string, error) {
				page = observed
				return "provider help\n", nil
			},
		},
		Declare: func(root *cli.CommandBuilder[config]) {
			root.Subcommands.CommandsFrom(func(_ context.Context, batch *cli.CommandBatch[config]) error {
				providerCalls++
				command := cli.Command[config]{
					Name: "remote",
				}
				target := batch.Command(command)
				shortcut := cli.CommandShortcut{
					Name: "quick",
					Args: []string{"unexpected"},
				}
				batch.Shortcut(target, shortcut)
				return nil
			})
		},
	}
	app := clitest.Compile(t, definition)

	for _, args := range [][]string{
		{"help", "quick"},
		{"quick", "--help"},
	} {
		page = cli.HelpPage{}
		var output strings.Builder
		request := cli.RunRequest{
			Args:   args,
			Stdout: &output,
		}
		if err := app.Run(t.Context(), request); err != nil {
			t.Fatalf("Run(%s) error = %v", strings.Join(args, " "), err)
		}
		if output.String() != "provider help\n" {
			t.Fatalf("Run(%s) output = %q, want %q", strings.Join(args, " "), output.String(), "provider help\n")
		}
		if got := strings.Join(page.SelectedPath, "/"); got != "remote" {
			t.Fatalf("selected path = %q, want %q", got, "remote")
		}
		if got := strings.Join(page.RequestedPath, "/"); got != "quick" {
			t.Fatalf("requested path = %q, want %q", got, "quick")
		}
	}
	if providerCalls != 2 {
		t.Fatalf("provider calls = %d, want 2", providerCalls)
	}
}

func TestShortcutHelpProbePreservesHelpSpellingAfterEndOfOptions(t *testing.T) {
	t.Parallel()
	type rootConfig struct{}
	type targetConfig struct {
		First  string
		Second string
	}

	helpRendered := false
	var observed targetConfig
	definition := cli.Definition[rootConfig]{
		Name: "tool",
		Help: cli.HelpConfig{
			Renderer: func(_ context.Context, _ cli.HelpPage, _ cli.TextFormat) (string, error) {
				helpRendered = true
				return "help\n", nil
			},
		},
		Declare: func(root *cli.CommandBuilder[rootConfig]) {
			command := cli.Command[targetConfig]{
				Name: "remote",
				Declare: func(command *cli.CommandBuilder[targetConfig]) {
					command.Arguments.String(&command.Config.First, "first")
					command.Arguments.String(&command.Config.Second, "second")
					shortcut := cli.CommandShortcut{
						Name: "quick",
						Args: []string{"fixed"},
					}
					command.Shortcut(shortcut)
				},
				Run: func(_ context.Context, config *targetConfig) error {
					observed = *config
					return nil
				},
			}
			root.Subcommands.Command(command)
		},
	}
	app := clitest.Compile(t, definition)
	request := cli.RunRequest{
		Args: []string{"quick", "--", "--help"},
	}
	if err := app.Run(t.Context(), request); err != nil {
		t.Fatalf("Run(quick -- --help) error = %v", err)
	}
	if helpRendered {
		t.Fatal("Run(quick -- --help) rendered Help")
	}
	want := targetConfig{
		First:  "fixed",
		Second: "--help",
	}
	if observed != want {
		t.Fatalf("shortcut target values = %+v, want %+v", observed, want)
	}
}

func TestDefaultHelpAlienctlPreservesFormBoundariesAndSafeClosure(t *testing.T) {
	t.Parallel()
	const (
		legacySpelling  cli.FlagSpellingID     = 1
		currentSpelling cli.FlagSpellingID     = 2
		hiddenSpelling  cli.FlagSpellingID     = 3
		shortSpelling   cli.FlagSpellingID     = 4
		tractorValue    cli.ValueDomainEntryID = 10
		beamValue       cli.ValueDomainEntryID = 11
		hiddenValue     cli.ValueDomainEntryID = 12
	)
	page := cli.HelpPage{
		ApplicationName: "alienctl",
		Labels: cli.HelpLabels{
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
		},
		SelectedPath: []string{"scan"},
		Description: cli.Description{
			Long: "Scan a sector and classify encountered objects.",
		},
		Release: cli.ReleaseLifecycle{
			DeprecatedIn: "3",
			Reason:       "use survey for new missions",
		},
		LifecycleState: cli.LifecycleStateDeprecated,
		Runnable:       true,
		Usage: []string{
			"alienctl scan [flags] <SECTOR>",
			"alienctl scan [flags] object <OBJECT...>",
		},
		ArgumentForms: []cli.HelpArgumentForm{
			{
				Terms: []cli.HelpArgumentTerm{
					{
						Name:        "SECTOR",
						Description: "Sector coordinate.",
						Count:       cli.Count.Exactly(1),
					},
				},
			},
			{
				Terms: []cli.HelpArgumentTerm{
					{
						Literal: "object",
						Count:   cli.Count.Exactly(1),
					},
					{
						Name:        "OBJECT",
						Description: "Object identifiers.",
						Count:       cli.Count.OneOrMore(),
					},
				},
			},
		},
		FlagGroups: []cli.HelpFlagGroup{{
			Title: "Scan options",
			Flags: []cli.HelpFlag{{
				FlagSpellings: []cli.FlagSpellingID{legacySpelling, currentSpelling, shortSpelling},
				ValueName:     "MODE",
				Description:   "Select scanner mode.",
				ValueDomainUses: []cli.HelpValueDomainUse{{
					Kind:    cli.ValueDomainUseDestination,
					Entries: []cli.ValueDomainEntryID{tractorValue, beamValue},
				}},
			}},
		}, {
			Title: "Secrets",
			Flags: []cli.HelpFlag{{
				Sensitive:     true,
				FlagSpellings: []cli.FlagSpellingID{hiddenSpelling},
				ValueName:     "TOKEN",
				Description:   "Authenticate the scanner.",
				ValueDomainUses: []cli.HelpValueDomainUse{{
					Kind:    cli.ValueDomainUseDestination,
					Entries: []cli.ValueDomainEntryID{hiddenValue},
				}},
			}},
		}},
		FlagSpellings: map[cli.FlagSpellingID]cli.HelpFlagSpelling{
			legacySpelling: {
				ID: legacySpelling,
				Spelling: cli.FlagSpelling{
					Kind:       cli.FlagSpellingLong,
					Text:       "--method",
					ValueMode:  cli.FlagValueModeRequired,
					ValueForms: []cli.FlagValueForm{cli.FlagValueFormSeparate, cli.FlagValueFormAssigned},
				},
				Release: cli.ReleaseLifecycle{
					DeprecatedIn: "2",
					Reason:       "use mode",
				}, LifecycleState: cli.LifecycleStateDeprecated,
				Replacement: hiddenSpelling,
			},
			currentSpelling: {
				ID: currentSpelling,
				Spelling: cli.FlagSpelling{
					Kind:       cli.FlagSpellingLong,
					Text:       "--mode",
					ValueMode:  cli.FlagValueModeRequired,
					ValueForms: []cli.FlagValueForm{cli.FlagValueFormAssigned},
				},
			},
			shortSpelling: {
				ID: shortSpelling,
				Spelling: cli.FlagSpelling{
					Kind:       cli.FlagSpellingShort,
					Text:       "-m",
					ValueMode:  cli.FlagValueModeRequired,
					ValueForms: []cli.FlagValueForm{cli.FlagValueFormJoined, cli.FlagValueFormSeparate},
				},
			},
			hiddenSpelling: {
				ID: hiddenSpelling,
				Spelling: cli.FlagSpelling{
					Kind:       cli.FlagSpellingLong,
					Text:       "--classified",
					ValueMode:  cli.FlagValueModeOptional,
					ValueForms: []cli.FlagValueForm{cli.FlagValueFormAssigned},
					Sensitive:  true,
					ImplicitValue: &cli.ValueDefault{
						HasRepresentation: true, Scalar: &cli.ValueLiteral{
							Type: cli.ValueType{
								Kind: cli.ValueKindString,
							},
							Text:      "ultraviolet",
							Sensitive: true,
						},
						Sensitive: true,
					},
				},
			},
		},
		ValueDomainEntries: map[cli.ValueDomainEntryID]cli.HelpValueDomainEntry{
			tractorValue: {
				ID:          tractorValue,
				Kind:        cli.ValueDomainEntryCanonical,
				Name:        "tractor",
				Description: "Tractor scan.",
			},
			beamValue: {
				ID:          beamValue,
				Kind:        cli.ValueDomainEntryAlias,
				Name:        "beam",
				Canonical:   tractorValue,
				Replacement: hiddenValue,
			},
			hiddenValue: {
				ID:          hiddenValue,
				Kind:        cli.ValueDomainEntryCanonical,
				Name:        "ultraviolet",
				Description: "classified scan",
			},
		},
		Examples: []cli.Example{
			{
				Description: "Preserve an opaque operator note exactly.",
				CommandLine: "alienctl scan A-17 --note='two  spaces'",
			},
		},
	}

	plain, err := cli.DefaultHelp(cli.DefaultHelpConfig{})(t.Context(), page, cli.TextFormat{})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"deprecated 3: use survey for new missions",
		"alienctl scan [flags] <SECTOR>",
		"alienctl scan [flags] object <OBJECT...>",
		"<SECTOR>",
		"object",
		"<OBJECT...>",
		"--method MODE",
		"--method=MODE",
		"[deprecated 2: use mode]",
		"--mode=MODE",
		"-mMODE",
		"-m MODE",
		"MODE:",
		"tractor - Tractor scan.",
		"beam (alias for tractor)",
		"  alienctl scan A-17 --note='two  spaces'",
	} {
		if !strings.Contains(plain, want) {
			t.Fatalf("manual Help missing %q:\n%s", want, plain)
		}
	}
	for _, forbidden := range []string{"--classified", "ultraviolet", "classified scan", "use --classified"} {
		if strings.Contains(plain, forbidden) {
			t.Fatalf("closure/sensitivity leak %q:\n%s", forbidden, plain)
		}
	}
	if strings.Count(plain, "alienctl scan [flags] <SECTOR>") != 1 ||
		strings.Count(plain, "alienctl scan [flags] object <OBJECT...>") != 1 {
		t.Fatalf("Arguments repeated full command usage:\n%s", plain)
	}
	if !strings.Contains(plain, "Arguments:\n  <SECTOR>  Sector coordinate.\n\n  object <OBJECT...>\n") {
		t.Fatalf("argument forms lost local grouping:\n%s", plain)
	}
}

func TestDefaultHelpAlienctlCancellation(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	text, err := cli.DefaultHelp(cli.DefaultHelpConfig{})(ctx, cli.HelpPage{
		ApplicationName: "alienctl",
		Usage:           []string{"alienctl"},
	}, cli.TextFormat{})
	if !errors.Is(err, context.Canceled) || text != "" {
		t.Fatalf("canceled DefaultHelp = %q, %v", text, err)
	}
}

func TestDefaultHelpAlienctlEscapesPresentationControls(t *testing.T) {
	t.Parallel()
	const (
		modeSpelling cli.FlagSpellingID     = 1
		orbit        cli.ValueDomainEntryID = 1
		warp         cli.ValueDomainEntryID = 2
	)
	page := cli.HelpPage{
		ApplicationName: "alienctl",
		Description: cli.Description{
			Long: "safe\x1b[31m description",
		},
		Usage: []string{"alienctl scan\t<TARGET>"},
		Examples: []cli.Example{{
			CommandLine: "alienctl scan A-17\t\x1b[2J",
		}},
		FlagGroups: []cli.HelpFlagGroup{{
			Flags: []cli.HelpFlag{{
				FlagSpellings: []cli.FlagSpellingID{modeSpelling},
				ValueName:     "MODE\x1b[32m",
				ValueDomainUses: []cli.HelpValueDomainUse{{
					Kind:    cli.ValueDomainUseDestination,
					Entries: []cli.ValueDomainEntryID{orbit, warp},
				}},
			}},
		}},
		FlagSpellings: map[cli.FlagSpellingID]cli.HelpFlagSpelling{
			modeSpelling: {
				ID: modeSpelling,
				Spelling: cli.FlagSpelling{
					Kind:      cli.FlagSpellingLong,
					Text:      "--mode",
					ValueMode: cli.FlagValueModeRequired,
				},
			},
		},
		ValueDomainEntries: map[cli.ValueDomainEntryID]cli.HelpValueDomainEntry{
			orbit: {
				ID:          orbit,
				Kind:        cli.ValueDomainEntryCanonical,
				Name:        "orbit",
				Description: "safe\x1b[35m route",
			},
			warp: {
				ID:          warp,
				Kind:        cli.ValueDomainEntryCanonical,
				Name:        "warp",
				Description: "controlled route",
			},
		},
	}
	text, err := cli.DefaultHelp(cli.DefaultHelpConfig{})(t.Context(), page, cli.TextFormat{})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(text, "\x1b") || !strings.Contains(text, `safe\x1b[31m description`) ||
		!strings.Contains(text, `alienctl scan\x09<TARGET>`) ||
		!strings.Contains(text, `alienctl scan A-17\x09\x1b[2J`) ||
		!strings.Contains(text, `MODE\x1b[32m:`) ||
		!strings.Contains(text, `orbit - safe\x1b[35m route`) {
		t.Fatalf("Help control-character escaping = %q", text)
	}
}

func TestDefaultHelpConfiguredSectionsSelectPresentationOnly(t *testing.T) {
	t.Parallel()
	definition := alienctlHelpDefinition(false)
	definition.Help.Renderer = cli.DefaultHelp(cli.DefaultHelpConfig{
		Sections: []cli.HelpSection{cli.HelpSectionUsage},
	})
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
	if !strings.Contains(text, "Usage") {
		t.Fatalf("configured Help missing Usage section:\n%s", text)
	}
	if strings.Contains(text, "Coordinate peaceful first-contact field operations.") ||
		strings.Contains(text, "Field operations") || strings.Contains(text, "Examples") {
		t.Fatalf("configured Help rendered unselected sections:\n%s", text)
	}
}

// Direct rendering uses the label authority on the supplied HelpPage. The
// historical direct-renderer fallback-label case no longer describes this API.
func TestDirectDefaultHelpUsesPageUsageLabelWithoutInventingOne(t *testing.T) {
	t.Parallel()
	render := cli.DefaultHelp(cli.DefaultHelpConfig{
		Sections: []cli.HelpSection{cli.HelpSectionUsage},
	})
	page := cli.HelpPage{
		ApplicationName: "alienctl",
		Usage:           []string{"alienctl inspect"},
	}
	unlabeled, err := render(t.Context(), page, cli.TextFormat{
		Width: 80,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(unlabeled, "alienctl inspect") || strings.Contains(unlabeled, "Usage") {
		t.Fatalf("direct renderer invented missing label or lost usage: %q", unlabeled)
	}
	page.Labels.Usage = "Invocation syntax"
	labeled, err := render(t.Context(), page, cli.TextFormat{
		Width: 80,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(labeled, "Invocation syntax") || !strings.Contains(labeled, "alienctl inspect") {
		t.Fatalf("direct renderer ignored explicit usage label: %q", labeled)
	}
}

func TestRenderCancellationRetainsCustomCause(t *testing.T) {
	t.Parallel()
	cause := errors.New("renderer cancellation cause")
	ctx, cancel := context.WithCancelCause(t.Context())
	cancel(cause)
	renderer := cli.DefaultHelp(cli.DefaultHelpConfig{
		Sections: []cli.HelpSection{cli.HelpSectionOverview},
	})
	if _, err := renderer(ctx, cli.HelpPage{
		Description: cli.Description{
			Long: "help text",
		},
	}, cli.TextFormat{
		Width: 60,
	}); !errors.Is(err, cause) {
		t.Fatalf("default renderer error=%v, want cancellation cause", err)
	}
}

func TestDefaultHelpPreservesWriterPresentationWidth(t *testing.T) {
	t.Parallel()
	page := cli.HelpPage{
		Description: cli.Description{
			Long: "A highly descriptive command summary that contains enough ordinary words to wrap differently between a narrow terminal and a wide terminal without requiring any special formatting.",
		},
	}
	renderer := cli.DefaultHelp(cli.DefaultHelpConfig{
		Sections: []cli.HelpSection{cli.HelpSectionOverview},
	})
	narrow, err := renderer(t.Context(), page, cli.TextFormat{
		Width: 29,
	})
	if err != nil {
		t.Fatal(err)
	}
	wide, err := renderer(t.Context(), page, cli.TextFormat{
		Width: 100,
	})
	if err != nil {
		t.Fatal(err)
	}
	if narrow == wide || len(strings.Split(narrow, "\n")) <= len(strings.Split(wide, "\n")) {
		t.Fatalf("width failed to affect wrapping: narrow=%q wide=%q", narrow, wide)
	}
	for line := range strings.SplitSeq(strings.TrimSuffix(narrow, "\n"), "\n") {
		if len(line) > 29 {
			t.Fatalf("ASCII Help line exceeds width: %q", line)
		}
	}
	zero, err := renderer(t.Context(), page, cli.TextFormat{})
	if err != nil {
		t.Fatal(err)
	}
	negative, err := renderer(t.Context(), page, cli.TextFormat{
		Width: -1,
	})
	if err != nil {
		t.Fatal(err)
	}
	plain, err := renderer(t.Context(), page, cli.TextFormat{
		Width: 80,
	})
	if err != nil {
		t.Fatal(err)
	}
	if zero != plain || negative != plain {
		t.Fatal("invalid width must fall back to 80-column plain presentation")
	}
}

func TestDirectTextFormatIsNotCappedAndLiteralLinesRemainLiteral(t *testing.T) {
	t.Parallel()
	page := cli.HelpPage{
		Description: cli.Description{
			Long: strings.Repeat("literal plain words ", 25),
		},
	}
	renderer := cli.DefaultHelp(cli.DefaultHelpConfig{
		Sections: []cli.HelpSection{cli.HelpSectionOverview},
	})
	long, err := renderer(t.Context(), page, cli.TextFormat{
		Width: 200,
	})
	if err != nil {
		t.Fatal(err)
	}
	medium, err := renderer(t.Context(), page, cli.TextFormat{
		Width: 120,
	})
	if err != nil {
		t.Fatal(err)
	}
	short, err := renderer(t.Context(), page, cli.TextFormat{
		Width: 80,
	})
	if err != nil {
		t.Fatal(err)
	}
	if long == medium || len(strings.Split(long, "\n")) >= len(strings.Split(medium, "\n")) {
		t.Fatalf("direct width 200 was capped at 120 or ignored: width200=%q width120=%q", long, medium)
	}
	if medium == short || len(strings.Split(medium, "\n")) >= len(strings.Split(short, "\n")) {
		t.Fatalf("direct width 120 was capped at 80 or ignored: width120=%q width80=%q", medium, short)
	}
	for _, width := range []int{0, -1, -200} {
		fallback, err := renderer(t.Context(), page, cli.TextFormat{
			Width: width,
		})
		if err != nil {
			t.Fatal(err)
		}
		if fallback != short {
			t.Fatalf("invalid width %d changed fallback presentation", width)
		}
	}
}

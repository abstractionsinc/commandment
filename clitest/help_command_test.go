package clitest_test

import (
	"context"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

type helpGroupConfig struct {
	Verbose bool
	Color   bool
	Mode    string
	Free    string
}

// helpGroupApplication authors both static Help group families and the
// declaration population used by real Completion observations. The renderer
// retains the actual HelpPage produced by the application, not a fabricated one.
func helpGroupApplication(t *testing.T) (cli.Application, func() cli.HelpPage) {
	t.Helper()
	var pages []cli.HelpPage
	render := func(_ context.Context, page cli.HelpPage, _ cli.TextFormat) (string, error) {
		pages = append(pages, page)
		return "help", nil
	}
	definition := cli.Definition[helpGroupConfig]{
		Name: "alienctl",
		Help: cli.HelpConfig{
			Renderer: render,
		},
		Declare: func(root *cli.CommandBuilder[helpGroupConfig]) {
			root.Flags.HelpGroup("Global", func(flags *cli.Flags[helpGroupConfig]) {
				verbose := flags.Bool(&root.Config.Verbose).Description("verbose output")
				verbose.Long("verbose")
				verbose.Short('v')
				flags.Bool(&root.Config.Color).Long("color")
			})
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(builder *cli.ValueDomainBuilder[string]) {
				builder.Value("prod", "production").Description("Production environment")
				builder.Value("dev", "development").Description("Development environment")
			})
			mode := root.Values.Value(&root.Config.Mode, domain)
			root.Flags.HelpGroup("Output", func(flags *cli.Flags[helpGroupConfig]) {
				flags.ValueFor(mode).Long("mode")
			})
			complete := func(context.Context, *helpGroupConfig, cli.ValueCompletionRequest) (cli.CompletionContribution, error) {
				contribution := cli.CompletionContribution{
					Candidates: []cli.CompletionCandidate{{
						Value: "callback-free",
					}},
				}
				return contribution, nil
			}
			root.Flags.String(&root.Config.Free).CompleteBy(complete).Long("free")
			root.Arguments.Literal("stop")
			root.Subcommands.HelpGroup("Main", func(commands *cli.Subcommands[helpGroupConfig]) {
				command := cli.Command[struct{}]{
					Name: "child",
					Description: cli.Description{
						Short: "child short",
					},
				}
				commands.Command(command)
				commands.Command(cli.Command[struct{}]{
					Name: "status",
				})
			})
			root.Subcommands.HelpGroup("Admin", func(commands *cli.Subcommands[helpGroupConfig]) {
				commands.Command(cli.Command[struct{}]{
					Name: "reset",
				})
			}).OrderByName()
		},
	}
	app := clitest.Compile(t, definition)
	return app, func() cli.HelpPage {
		t.Helper()
		if len(pages) == 0 {
			t.Fatal("application did not render a HelpPage")
		}
		return pages[len(pages)-1]
	}
}

// Static Help group membership is proved from the compiled Schema and the
// detached Reference observation, including complete ordered relationships and
// exact non-membership. The HelpPage checks use the same authored application
// and prove only presentation facts of the page actually rendered.
func TestHelpGroupStaticSchemaReference(t *testing.T) {
	t.Parallel()
	app, page := helpGroupApplication(t)
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	root := clitest.RootCommand()
	child := root.Command("child")
	status := root.Command("status")
	reset := root.Command("reset")
	domain := root.Flag("--mode").Value().Domain(cli.ValueDomainUseDestination)
	static := []clitest.StaticDeclarationExpectation{
		root.HelpCommandGroup("Main").Exists(),
		root.HelpCommandGroup("Main").Kind(cli.HelpGroupDeclared),
		root.HelpCommandGroup("Main").Title("Main"),
		root.HelpCommandGroup("Main").Order(cli.HelpGroupOrderDeclaration),
		root.HelpCommandGroup("Main").EntriesExactly(child.CanonicalEntry(), status.CanonicalEntry()),
		root.HelpCommandGroup("Admin").Order(cli.HelpGroupOrderName),
		root.HelpCommandGroup("Admin").EntriesExactly(reset.CanonicalEntry()),
		root.HelpCommandGroup("Missing").DoesNotExist(),
		root.HelpCommandGroupAt(99).DoesNotExist(),
		root.HelpFlagGroup("Global").Exists(),
		root.HelpFlagGroup("Global").Kind(cli.HelpGroupDeclared),
		root.HelpFlagGroup("Global").Title("Global"),
		root.HelpFlagGroup("Global").Order(cli.HelpGroupOrderDeclaration),
		root.HelpFlagGroup("Global").FlagsExactly(root.Flag("--verbose"), root.Flag("--color")),
		root.HelpFlagGroup("Output").FlagsExactly(root.Flag("--mode")),
		root.HelpFlagGroup("Missing").DoesNotExist(),
		root.HelpFlagGroupAt(99).DoesNotExist(),
		root.Flag("--verbose").Spelling("--verbose").Exists(),
		root.Flag("--verbose").Spelling("-v").Exists(),
		root.Flag("--verbose").Spelling("--quiet").DoesNotExist(),
		domain.Entry("prod").Exists(),
		domain.Entry("prod").Kind(cli.ValueDomainEntryCanonical),
		domain.EntriesExactly(domain.Entry("prod"), domain.Entry("dev")),
		domain.Entry("missing").DoesNotExist(),
	}
	schemaExpectations := make([]clitest.SchemaExpectation, len(static))
	referenceExpectations := make([]clitest.ReferenceExpectation, len(static))
	for index, expectation := range static {
		schemaExpectations[index] = expectation
		referenceExpectations[index] = expectation
	}
	schema.Require(t, schemaExpectations...)
	reference.Require(t, referenceExpectations...)
	referenceExpectations2 := []clitest.ReferenceExpectation{
		root.Flag("--verbose").Spelling("--verbose").Visible(),
		root.Flag("--verbose").Spelling("-v").Visible(),
	}
	reference.Require(t, referenceExpectations2...)

	var output strings.Builder
	ctx := t.Context()
	request := cli.RunRequest{
		Args:   []string{"--help"},
		Stdout: &output,
	}
	if err := app.Run(ctx, request); err != nil {
		t.Fatalf("Run(--help) error = %v", err)
	}
	presentation := []clitest.HelpPresentationExpectation{
		clitest.HelpCommandGroup("Main").CommandCount(2),
		clitest.HelpCommandGroup("Main").Command("child").Description(cli.Description{
			Short: "child short",
		}),
		clitest.HelpCommandGroup("Main").Command("reset").DoesNotExist(),
		clitest.HelpCommandGroup("Admin").CommandCount(1),
		clitest.HelpCommandGroup("Missing").DoesNotExist(),
		clitest.HelpFlagGroup("Global").FlagCount(2),
		clitest.HelpFlagGroup("Global").Flag("--verbose").SpellingCount(2),
		clitest.HelpFlagGroup("Global").Flag("--verbose").SpellingAt(0).Spelling(cli.FlagSpelling{
			Kind:      cli.FlagSpellingLong,
			Text:      "--verbose",
			ValueMode: cli.FlagValueModeNone,
			FixedValue: &cli.ValueDefault{
				HasRepresentation: true,
				Scalar: &cli.ValueLiteral{
					Type: cli.ValueType{
						Kind: cli.ValueKindBool,
					},
					Text: "true",
				},
			},
		}),
		clitest.HelpFlagGroup("Global").Flag("--color").Visible(),
		clitest.HelpFlagGroup("Global").Flag("--quiet").DoesNotExist(),
		clitest.HelpFlagSpelling("--verbose").Exists(),
		clitest.HelpFlagSpelling("--quiet").DoesNotExist(),
		clitest.HelpFlagGroup("Output").Flag("--mode").ValueDomainEntryCount(cli.ValueDomainUseDestination, 2),
		clitest.HelpFlagGroup("Output").Flag("--mode").ValueDomainEntryAt(cli.ValueDomainUseDestination, 0).Name("prod"),
		clitest.HelpValueDomainEntry("prod").Name("prod"),
		clitest.HelpValueDomainEntry("prod").Description("Production environment"),
		clitest.HelpValueDomainEntry("prod").Kind(cli.ValueDomainEntryCanonical),
		clitest.HelpValueDomainEntry("dev").Exists(),
		clitest.HelpValueDomainEntry("missing").DoesNotExist(),
	}
	testPage := page()
	clitest.RequireHelpPresentation(t, testPage, presentation...)
}

type completionCapabilityConfig struct {
	Seed  string
	Free  string
	Files string
}

func TestHelpGroupsRetainProfileAndOrderedMembership(t *testing.T) {
	t.Parallel()
	type configuration struct {
		Profile                          string
		Verbose, Color, Quiet, Alternate bool
	}
	definition := cli.Definition[configuration]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[configuration]) {
			domain := cli.Value.Domain(cli.Value.Assign[string](), func(values *cli.ValueDomainBuilder[string]) { values.Value("one", "one"); values.Value("two", "two") })
			profile := root.Values.Value(&root.Config.Profile, domain)
			root.Values.Default(profile, "one")
			root.Flags.ValueFor(profile).Occurrences(cli.Count.Optional()).Long("profile")
			root.Flags.HelpGroup("Common", func(flags *cli.Flags[configuration]) { flags.Bool(&root.Config.Quiet).Long("quiet") })
			root.Profiles.Switch(profile, func(cases *cli.GrammarProfileCases[configuration, string]) {
				cases.Case("one", func(active *cli.CommandBuilder[configuration]) {
					active.Subcommands.HelpGroup("Commands", func(commands *cli.Subcommands[configuration]) {
						commands.Command(cli.Command[struct{}]{
							Name: "first",
						})
						provideCommands := func(context.Context, *cli.CommandBatch[configuration]) error { return nil }
						commands.CommandsFrom(provideCommands)
					}).OrderByName()
					active.Flags.HelpGroup("Options", func(flags *cli.Flags[configuration]) {
						flags.Bool(&active.Config.Verbose).Long("verbose")
						flags.Bool(&active.Config.Color).Long("color")
					})
				})
				cases.Case("two", func(active *cli.CommandBuilder[configuration]) {
					active.Subcommands.HelpGroup("Commands", func(commands *cli.Subcommands[configuration]) {
						commands.Command(cli.Command[struct{}]{
							Name: "second",
						})
					})
					active.Flags.HelpGroup("Options", func(flags *cli.Flags[configuration]) { flags.Bool(&active.Config.Alternate).Long("alternate") })
				})
			})
		},
	}
	app, compileErr := cli.Compile(definition)
	if compileErr != nil {
		diagnostics := cli.Diagnostics(compileErr)
		t.Fatalf("fixture: %v %+v", compileErr, diagnostics)
	}
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	s := schema.Schema()
	r, err := reference.Reference()
	if err != nil {
		t.Fatal(err)
	}
	sr := s.Commands[s.Root]
	rr := r.Commands[r.Root]
	// Group titles can coincide across profiles. Confirm the independently
	// authored groups and the kinds of their members before testing locators.
	var commandIndexes, flagIndexes []int
	for index, group := range sr.Help.CommandGroups {
		if group.Title == "Commands" {
			commandIndexes = append(commandIndexes, index)
		}
	}
	for index, group := range sr.Help.FlagGroups {
		if group.Title == "Options" {
			flagIndexes = append(flagIndexes, index)
		}
	}
	if len(commandIndexes) != 2 {
		t.Fatalf("missing authored group profiles (check 1): len(commandIndexes) = %d, want %d", len(commandIndexes), 2)
	}
	if len(flagIndexes) != 2 {
		t.Fatalf("missing authored group profiles (check 2): len(flagIndexes) = %d, want %d", len(flagIndexes), 2)
	}

	var one cli.GrammarProfileID
	for id, profile := range sr.Profiles.Profiles {
		if profile.Value == "one" {
			one = id
		}
	}
	firstCommands := sr.Help.CommandGroups[commandIndexes[0]]
	firstFlags := sr.Help.FlagGroups[flagIndexes[0]]
	if one == 0 {
		t.Fatal("invalid group premise (check 1): one == 0 = true, want false")
	}
	if firstCommands.Profile != one {
		t.Fatal("invalid group premise (check 2): firstCommands.Profile != one = true, want false")
	}
	if firstFlags.Profile != one {
		t.Fatal("invalid group premise (check 3): firstFlags.Profile != one = true, want false")
	}
	if len(firstCommands.Entries) != 2 {
		t.Fatalf("invalid group premise (check 4): len(firstCommands.Entries) = %d, want %d", len(firstCommands.Entries), 2)
	}
	if firstCommands.Entries[0].Kind != cli.HelpCommandGroupEntryCommandEntry {
		t.Fatalf("invalid group premise (check 5): firstCommands.Entries[0].Kind = %v, want %v", firstCommands.Entries[0].Kind, cli.HelpCommandGroupEntryCommandEntry)
	}
	if firstCommands.Entries[1].Kind != cli.HelpCommandGroupEntryCommandProvider {
		t.Fatalf("invalid group premise (check 6): firstCommands.Entries[1].Kind = %v, want %v", firstCommands.Entries[1].Kind, cli.HelpCommandGroupEntryCommandProvider)
	}
	if len(firstFlags.Flags) != 2 {
		t.Fatalf("invalid group premise (check 7): len(firstFlags.Flags) = %d, want %d", len(firstFlags.Flags), 2)
	}
	if sr.Help.CommandGroups[commandIndexes[1]].Profile == firstCommands.Profile {
		t.Fatal("invalid group premise (check 8): sr.Help.CommandGroups[commandIndexes[1]].Profile == firstCommands.Profile = true, want false")
	}
	if sr.Help.FlagGroups[flagIndexes[1]].Profile == firstFlags.Profile {
		t.Fatal("invalid group premise (check 9): sr.Help.FlagGroups[flagIndexes[1]].Profile == firstFlags.Profile = true, want false")
	}

	if len(rr.Help.CommandGroups) != len(sr.Help.CommandGroups) {
		t.Fatalf("reference lost authored groups (check 1): len(rr.Help.CommandGroups) = %d, want %d", len(rr.Help.CommandGroups), len(sr.Help.CommandGroups))
	}
	if len(rr.Help.FlagGroups) != len(sr.Help.FlagGroups) {
		t.Fatalf("reference lost authored groups (check 2): len(rr.Help.FlagGroups) = %d, want %d", len(rr.Help.FlagGroups), len(sr.Help.FlagGroups))
	}

	root := clitest.RootCommand()
	cg := root.HelpCommandGroupAt(commandIndexes[0])
	fg := root.HelpFlagGroupAt(flagIndexes[0])
	common := root.HelpFlagGroup("Common")
	// Expected identity derives from authored command/profile and provider
	// coordinates, not the group membership under test.
	first := root.Command("first").CanonicalEntry()
	provider := root.ProviderAt(0)
	// The verbose and color declarations are profile-specific. Use their exact IDs
	// from the independent flag catalog, not the group relationship.
	var verbose, color cli.FlagID
	for id, flag := range s.Flags {
		for _, spellingID := range flag.Spellings {
			spelling := s.FlagSpellings[spellingID]
			if spelling.Spelling.Text == "--verbose" && flag.Profile == one {
				verbose = id
			}
			if spelling.Spelling.Text == "--color" && flag.Profile == one {
				color = id
			}
		}
	}
	if verbose == 0 {
		t.Fatal("invalid flag catalog (check 1): verbose == 0 = true, want false")
	}
	if color == 0 {
		t.Fatal("invalid flag catalog (check 2): color == 0 = true, want false")
	}

	flags := []clitest.FlagLocator{clitest.FlagByID(verbose), clitest.FlagByID(color)}
	entries := []clitest.HelpCommandGroupEntry{first, provider}
	retainedEntries := cg.EntriesExactly(entries...)
	retainedFlags := fg.FlagsExactly(flags...)
	entries[0] = root.Command("second").CanonicalEntry()
	flags[0] = root.Flag("--quiet")
	expectations := []clitest.StaticDeclarationExpectation{
		cg.Exists(), cg.Kind(cli.HelpGroupDeclared), cg.Title("Commands"), cg.Order(cli.HelpGroupOrderName), cg.Profile(root.GrammarProfile("one")), retainedEntries, cg.EntriesExactly(&first, &provider),
		fg.Exists(), fg.Kind(cli.HelpGroupDeclared), fg.Title("Options"), fg.Order(cli.HelpGroupOrderDeclaration), fg.Profile(root.GrammarProfile("one")), retainedFlags,
		common.NoProfile(), root.HelpCommandGroupAt(999).DoesNotExist(), root.HelpFlagGroupAt(999).DoesNotExist(), common.FlagsExactly(root.Flag("--quiet")), root.HelpCommandGroup("absent").DoesNotExist(), root.HelpFlagGroup("absent").DoesNotExist(),
		clitest.Command("absent").HelpCommandGroup("Commands").DoesNotExist(), clitest.Command("absent").HelpFlagGroup("Options").DoesNotExist(),
	}
	for _, e := range expectations {
		schema.Require(t, e)
		reference.Require(t, e)
	}
}

// Embedding a closed interface can satisfy its method set without supplying an
// admitted implementation. Constructor admission must still reject it.
type embeddedHelpGroupEntry struct{ clitest.HelpCommandGroupEntry }

func TestHelpCommandGroupRejectsUnsupportedMembers(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		entry clitest.HelpCommandGroupEntry
		want  string
	}{
		{
			name:  "nil",
			entry: nil,
			want:  "unsupported help command group entry",
		},
		{
			name:  "nil command entry",
			entry: (*clitest.CommandEntryLocator)(nil),
			want:  "nil help command group entry locator",
		},
		{
			name:  "nil provider",
			entry: (*clitest.CommandProviderLocator)(nil),
			want:  "nil help command group provider locator",
		},
		{
			name:  "embedded interface",
			entry: embeddedHelpGroupEntry{},
			want:  "unsupported help command group entry",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			defer func() {
				got, ok := recover().(string)
				if !ok || !strings.Contains(got, tc.want) {
					t.Fatalf("admission panic = %q, want %q", got, tc.want)
				}
			}()
			clitest.RootCommand().HelpCommandGroup("Commands").EntriesExactly(tc.entry)
		})
	}
}

// an index beyond the complete presentation collection is definite
// absence, not an invalid coordinate and not an unresolved one.
func TestHelpCommandGroupIndexBeyondPageIsDefinitelyAbsent(t *testing.T) {
	t.Parallel()
	page := helpRenderedPage(t)
	helpPresentationExpectations := []clitest.HelpPresentationExpectation{
		clitest.HelpCommandGroupAt(0).Exists(),
		clitest.HelpCommandGroupAt(99).DoesNotExist(),
	}
	clitest.RequireHelpPresentation(t, page, helpPresentationExpectations...)
}

// This tests clitest's public contract for an already-observed HelpPage. The
// groups are supplied by a public caller; no CLI producer claim is inferred.
func TestHelpCommandScopeUsesGroupOwnership(t *testing.T) {
	t.Parallel()
	page := cli.HelpPage{
		CommandGroups: []cli.HelpCommandGroup{
			{
				Title: "first",
				Commands: []cli.HelpCommand{
					{
						Name: "shared",
					},
					{
						Name: "first-only",
					},
				},
			},
			{
				Title: "second",
				Commands: []cli.HelpCommand{
					{
						Name: "shared",
					},
					{
						Name: "second-only",
					},
				},
			},
		},
	}
	expectations := []clitest.HelpPresentationExpectation{
		clitest.HelpCommand("second-only").Exists(),
		clitest.HelpCommand("missing").DoesNotExist(),
		clitest.HelpCommandGroup("first").Command("shared").Exists(),
		clitest.HelpCommandGroupAt(1).Command("shared").Exists(),
		clitest.HelpCommandGroupAt(0).CommandAt(0).Exists(),
		clitest.HelpCommandGroup("first").Command("second-only").DoesNotExist(),
	}
	clitest.RequireHelpPresentation(t, page, expectations...)
}

// The public HelpPage boundary admits caller-held presentation records. These
// one-hot command rows distinguish each behavior marker from the other markers.
func TestHelpCommandPresentationProperties(t *testing.T) {
	t.Parallel()
	page := cli.HelpPage{
		CommandGroups: []cli.HelpCommandGroup{{
			Title: "Commands",
			Commands: []cli.HelpCommand{
				{
					Name:           "hidden",
					Hidden:         true,
					Origin:         cli.DeclarationOriginApplication,
					CommandEntry:   1,
					LifecycleState: cli.LifecycleStateDeprecated,
				},
				{
					Name:           "default",
					Default:        true,
					CommandEntry:   2,
					LifecycleState: cli.LifecycleStateCurrent,
				},
				{
					Name:         "runnable",
					Runnable:     true,
					CommandEntry: 3,
				},
				{
					Name:           "parent",
					HasSubcommands: true,
					CommandEntry:   4,
				},
				{
					Name:        "help",
					Kind:        cli.HelpCommandAction,
					Origin:      cli.DeclarationOriginFrontend,
					ActionEntry: 5,
				},
			},
		}},
	}
	hidden, def, runnable, parent, action := clitest.HelpCommand("hidden"), clitest.HelpCommand("default"), clitest.HelpCommand("runnable"), clitest.HelpCommand("parent"), clitest.HelpCommand("help")
	cases := []struct {
		name string
		good clitest.HelpPresentationExpectation
	}{
		{
			name: "hidden",
			good: hidden.Hidden(),
		},
		{
			name: "visible",
			good: def.Visible(),
		},
		{
			name: "default",
			good: def.Default(),
		},
		{
			name: "not-default",
			good: hidden.NotDefault(),
		},
		{
			name: "runnable",
			good: runnable.Runnable(),
		},
		{
			name: "not-runnable",
			good: parent.NotRunnable(),
		},
		{
			name: "subcommands",
			good: parent.HasSubcommands(),
		},
		{
			name: "no-subcommands",
			good: runnable.NoSubcommands(),
		},
		{
			name: "origin",
			good: hidden.Origin(cli.DeclarationOriginApplication),
		},
		{
			name: "lifecycle",
			good: hidden.Lifecycle(cli.LifecycleStateDeprecated),
		},
		{
			name: "action-identity",
			good: action.ActionEntryIdentityPresent(),
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			clitest.RequireHelpPresentation(t, page, c.good)
		})
	}
	// Independently toggle every Boolean against every row to reject field swaps.
	helpPresentationExpectations := []clitest.HelpPresentationExpectation{
		hidden.NotDefault(),
		hidden.NotRunnable(),
		hidden.NoSubcommands(),
		def.Visible(),
		def.NotRunnable(),
		def.NoSubcommands(),
		runnable.Visible(),
		runnable.NotDefault(),
		runnable.NoSubcommands(),
		parent.Visible(),
		parent.NotDefault(),
		parent.NotRunnable(),
	}
	clitest.RequireHelpPresentation(t, page, helpPresentationExpectations...)
}

func TestHelpGroupExistenceRetainsParentAuthority(t *testing.T) {
	t.Parallel()
	type configuration struct{ Verbose bool }
	definition := cli.Definition[configuration]{
		Name: "tool",
		Declare: func(root *cli.CommandBuilder[configuration]) {
			root.Flags.HelpGroup("Flags", func(flags *cli.Flags[configuration]) { flags.Bool(&root.Config.Verbose).Long("verbose") })
			root.Subcommands.HelpGroup("Commands", func(commands *cli.Subcommands[configuration]) {
				commands.Command(cli.Command[struct{}]{
					Name: "child",
				})
			})
		},
	}
	app := clitest.Compile(t, definition)
	root := clitest.RootCommand()
	absent := clitest.Command("missing")
	schema := clitest.Schema(app)
	reference := clitest.Reference(app, cli.ReferenceOptions{})
	group := root.HelpFlagGroup("Flags")
	if len(app.Schema().Commands[app.Schema().Root].Help.FlagGroups) == 0 {
		t.Fatal("fixture has no Help flag group")
	}
	for _, e := range []clitest.StaticDeclarationExpectation{root.HelpCommandGroup("Commands").Exists(), group.Exists(), root.HelpCommandGroup("Missing").DoesNotExist(), root.HelpFlagGroup("Missing").DoesNotExist(), absent.HelpCommandGroup("Missing").DoesNotExist(), absent.HelpFlagGroup("Missing").DoesNotExist()} {
		schema.Require(t, e)
		reference.Require(t, e)
	}
}

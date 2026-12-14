package clitest_test

import (
	"context"
	"strings"
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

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

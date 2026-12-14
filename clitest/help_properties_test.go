package clitest_test

import (
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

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

func TestHelpArgumentPresentationProperties(t *testing.T) {
	t.Parallel()
	valueType := cli.ValueType{
		Kind: cli.ValueKindString,
		Name: "path",
	}
	page := cli.HelpPage{
		ArgumentForms: []cli.HelpArgumentForm{{
			Terms: []cli.HelpArgumentTerm{
				{
					ID:      1,
					Kind:    cli.ArgumentTermLiteral,
					Literal: "into",
					Count:   cli.Count.Exactly(1),
					Hidden:  true,
				},
				{
					ID:        2,
					Kind:      cli.ArgumentTermTokens,
					Name:      "path",
					Type:      valueType,
					Count:     cli.Count.Exactly(2),
					Sensitive: true,
					TokenLanguage: &cli.TokenLanguageSyntax{
						Fragments: []string{"start", "end"},
					},
				},
			},
		}},
	}
	literal, tokens := clitest.HelpArgumentFormAt(0).TermAt(0), clitest.HelpArgumentFormAt(0).TermAt(1)
	cases := []struct {
		name string
		good clitest.HelpPresentationExpectation
	}{
		{
			name: "kind",
			good: literal.Kind(cli.ArgumentTermLiteral),
		},
		{
			name: "literal",
			good: literal.Literal("into"),
		},
		{
			name: "type",
			good: tokens.Type(valueType),
		},
		{
			name: "count",
			good: tokens.Count(cli.Count.Exactly(2)),
		},
		{
			name: "hidden",
			good: literal.Hidden(),
		},
		{
			name: "visible",
			good: tokens.Visible(),
		},
		{
			name: "sensitive",
			good: tokens.Sensitive(),
		},
		{
			name: "not-sensitive",
			good: literal.NotSensitive(),
		},
		{
			name: "fragments",
			good: tokens.TokenLanguageFragmentCount(2),
		},
		{
			name: "no-language",
			good: literal.TokenLanguageFragmentCount(0),
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			clitest.RequireHelpPresentation(t, page, c.good)
		})
	}
}

func TestHelpFlagPresentationProperties(t *testing.T) {
	t.Parallel()
	page := cli.HelpPage{
		FlagGroups: []cli.HelpFlagGroup{{
			Kind:  cli.HelpGroupInherited,
			Title: "Options",
			Flags: []cli.HelpFlag{
				{
					Flag:           1,
					FlagSpellings:  []cli.FlagSpellingID{1},
					Origin:         cli.DeclarationOriginApplication,
					Hidden:         true,
					Placement:      cli.FlagPlacementSubtree,
					LifecycleState: cli.LifecycleStateDeprecated,
				},
				{
					Flag:           2,
					FlagSpellings:  []cli.FlagSpellingID{2},
					Sensitive:      true,
					Placement:      cli.FlagPlacementCommand,
					LifecycleState: cli.LifecycleStateCurrent,
				},
				{
					ActionEntry: 3,
					ActionSpelling: cli.FlagSpelling{
						Text: "--help",
					},
					Origin: cli.DeclarationOriginFrontend,
				},
			},
		}},
		FlagSpellings: map[cli.FlagSpellingID]cli.HelpFlagSpelling{1: {
			ID: 1,
			Spelling: cli.FlagSpelling{
				Text: "--old",
			},
			LifecycleState: cli.LifecycleStateCurrent,
		}, 2: {
			ID: 2,
			Spelling: cli.FlagSpelling{
				Text: "--secret",
			},
			LifecycleState: cli.LifecycleStateDeprecated,
		}},
		ValueDomainEntries: map[cli.ValueDomainEntryID]cli.HelpValueDomainEntry{1: {
			ID:             1,
			Name:           "stable",
			Kind:           cli.ValueDomainEntryCanonical,
			Canonical:      1,
			LifecycleState: cli.LifecycleStateCurrent,
		}},
	}
	group := clitest.HelpFlagGroup("Options")
	old, secret, action := group.Flag("--old"), group.Flag("--secret"), group.ActionFlag("--help")
	cases := []struct {
		name string
		good clitest.HelpPresentationExpectation
	}{
		{
			name: "group-kind",
			good: group.Kind(cli.HelpGroupInherited),
		},
		{
			name: "flag-origin",
			good: old.Origin(cli.DeclarationOriginApplication),
		},
		{
			name: "action-identity",
			good: action.ActionEntryIdentityPresent(),
		},
		{
			name: "placement",
			good: old.Placement(cli.FlagPlacementSubtree),
		},
		{
			name: "hidden",
			good: old.Hidden(),
		},
		{
			name: "sensitive",
			good: secret.Sensitive(),
		},
		{
			name: "not-sensitive",
			good: old.NotSensitive(),
		},
		{
			name: "flag-lifecycle",
			good: old.Lifecycle(cli.LifecycleStateDeprecated),
		},
		{
			name: "spelling-lifecycle",
			good: old.SpellingAt(0).Lifecycle(cli.LifecycleStateCurrent),
		},
		{
			name: "domain-lifecycle",
			good: clitest.HelpValueDomainEntry("stable").Lifecycle(cli.LifecycleStateCurrent),
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			clitest.RequireHelpPresentation(t, page, c.good)
		})
	}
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

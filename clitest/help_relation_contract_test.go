package clitest_test

import (
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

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

func TestHelpDomainUsesAggregateByKindInSourceOrder(t *testing.T) {
	t.Parallel()
	const (
		firstA  cli.ValueDomainEntryID = 1
		firstB  cli.ValueDomainEntryID = 2
		ignored cli.ValueDomainEntryID = 3
		laterA  cli.ValueDomainEntryID = 4
		laterB  cli.ValueDomainEntryID = 5
	)
	uses := []cli.HelpValueDomainUse{
		{
			Kind:    cli.ValueDomainUseDestination,
			Entries: []cli.ValueDomainEntryID{firstA, firstB},
		},
		{
			Kind:    cli.ValueDomainUseMapKey,
			Entries: []cli.ValueDomainEntryID{ignored},
		},
		{
			Kind:    cli.ValueDomainUseDestination,
			Entries: []cli.ValueDomainEntryID{laterA, laterB},
		},
	}
	page := cli.HelpPage{
		ArgumentForms: []cli.HelpArgumentForm{
			{
				Terms: []cli.HelpArgumentTerm{
					{
						ValueDomainUses: uses,
					},
				},
			},
		},
		FlagGroups: []cli.HelpFlagGroup{
			{
				Title: "flags",
				Flags: []cli.HelpFlag{
					{
						FlagSpellings:   []cli.FlagSpellingID{1},
						ValueDomainUses: uses,
					},
				},
			},
		},
		FlagSpellings: map[cli.FlagSpellingID]cli.HelpFlagSpelling{
			1: {
				ID: 1,
				Spelling: cli.FlagSpelling{
					Text: "--mode",
				},
			},
		},
		ValueDomainEntries: map[cli.ValueDomainEntryID]cli.HelpValueDomainEntry{
			firstA: {
				ID:   firstA,
				Name: "first-a",
			},
			firstB: {
				ID:   firstB,
				Name: "first-b",
			},
			ignored: {
				ID:   ignored,
				Name: "ignored-map-key",
			},
			laterA: {
				ID:   laterA,
				Name: "later-a",
			},
			laterB: {
				ID:   laterB,
				Name: "later-b",
			},
		},
	}
	term := clitest.HelpArgumentFormAt(0).TermAt(0)
	flag := clitest.HelpFlagGroup("flags").Flag("--mode")
	expectations := []clitest.HelpPresentationExpectation{
		term.ValueDomainEntryCount(cli.ValueDomainUseDestination, 4),
		term.ValueDomainEntryAt(cli.ValueDomainUseDestination, 0).Name("first-a"),
		term.ValueDomainEntryAt(cli.ValueDomainUseDestination, 1).Name("first-b"),
		term.ValueDomainEntryAt(cli.ValueDomainUseDestination, 2).Name("later-a"),
		term.ValueDomainEntryAt(cli.ValueDomainUseDestination, 3).Name("later-b"),
		term.ValueDomainEntryCount(cli.ValueDomainUseMapKey, 1),
		term.ValueDomainEntryAt(cli.ValueDomainUseMapKey, 0).Name("ignored-map-key"),
		flag.ValueDomainEntryCount(cli.ValueDomainUseDestination, 4),
		flag.ValueDomainEntryAt(cli.ValueDomainUseDestination, 0).Name("first-a"),
		flag.ValueDomainEntryAt(cli.ValueDomainUseDestination, 1).Name("first-b"),
		flag.ValueDomainEntryAt(cli.ValueDomainUseDestination, 2).Name("later-a"),
		flag.ValueDomainEntryAt(cli.ValueDomainUseDestination, 3).Name("later-b"),
		flag.ValueDomainEntryCount(cli.ValueDomainUseMapKey, 1),
		flag.ValueDomainEntryAt(cli.ValueDomainUseMapKey, 0).Name("ignored-map-key"),
	}
	clitest.RequireHelpPresentation(t, page, expectations...)
}

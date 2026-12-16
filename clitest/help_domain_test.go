package clitest_test

import (
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestHelpValueDomainEntryIdentityUsesOrderedRelationship(t *testing.T) {
	t.Parallel()
	page := helpDomainPage()
	delete(page.ValueDomainEntries, 2)
	delete(page.ValueDomainEntries, 3)
	entry := clitest.HelpFlagGroup("flags").Flag("--mode").ValueDomainEntryAt(cli.ValueDomainUseDestination, 0)
	clitest.RequireHelpPresentation(t, page, entry.Exists(), entry.Name("alias"))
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

func TestHelpDomainUsePositionsRetainOrderedAuthority(t *testing.T) {
	t.Parallel()
	// Missing detail at index 0 does not change the count, order,
	// or the independently retained record at index 1.
	uses := []cli.HelpValueDomainUse{
		{
			Kind:    cli.ValueDomainUseDestination,
			Entries: []cli.ValueDomainEntryID{1},
		},
		{
			Kind:    cli.ValueDomainUseMapKey,
			Entries: []cli.ValueDomainEntryID{2},
		},
		{
			Kind: cli.ValueDomainUseDestination,
		},
		{
			Kind:    cli.ValueDomainUseDestination,
			Entries: []cli.ValueDomainEntryID{3, 3},
		},
	}
	page := cli.HelpPage{
		ArgumentForms: []cli.HelpArgumentForm{{
			Terms: []cli.HelpArgumentTerm{{
				ValueDomainUses: uses,
			}},
		}},
		FlagGroups: []cli.HelpFlagGroup{{
			Title: "Options",
			Flags: []cli.HelpFlag{{
				FlagSpellings:   []cli.FlagSpellingID{1},
				ValueDomainUses: uses,
			}},
		}},
		FlagSpellings: map[cli.FlagSpellingID]cli.HelpFlagSpelling{1: {
			ID: 1,
			Spelling: cli.FlagSpelling{
				Text: "--mode",
			},
		}},
		ValueDomainEntries: map[cli.ValueDomainEntryID]cli.HelpValueDomainEntry{2: {
			ID:   2,
			Name: "key",
		}, 3: {
			ID:   3,
			Name: "value",
		}},
	}
	flag := clitest.HelpFlagGroup("Options").Flag("--mode")
	term := clitest.HelpArgumentFormAt(0).TermAt(0)
	helpPresentationExpectations := []clitest.HelpPresentationExpectation{
		flag.ValueDomainEntryCount(cli.ValueDomainUseDestination, 3),
		term.ValueDomainEntryCount(cli.ValueDomainUseDestination, 3),
		flag.ValueDomainEntryCount(cli.ValueDomainUseMapKey, 1),
		term.ValueDomainEntryCount(cli.ValueDomainUseMapKey, 1),
		flag.ValueDomainEntryAt(cli.ValueDomainUseMapKey, 0).Name("key"),
		term.ValueDomainEntryAt(cli.ValueDomainUseMapKey, 0).Name("key"),
		flag.ValueDomainEntryAt(cli.ValueDomainUseDestination, 1).Name("value"),
		term.ValueDomainEntryAt(cli.ValueDomainUseDestination, 1).Name("value"),
		flag.ValueDomainEntryAt(cli.ValueDomainUseDestination, 2).Name("value"),
		term.ValueDomainEntryAt(cli.ValueDomainUseDestination, 2).Name("value"),
		flag.ValueDomainEntryAt(cli.ValueDomainUseDestination, 3).DoesNotExist(),
		term.ValueDomainEntryAt(cli.ValueDomainUseDestination, 3).DoesNotExist(),
	}
	clitest.RequireHelpPresentation(t, page, helpPresentationExpectations...)
}

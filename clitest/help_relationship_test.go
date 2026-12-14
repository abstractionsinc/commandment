package clitest_test

import (
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// An action entry owns inline syntax. Inactive ordinary spelling references
// cannot create an action-owned spelling identity in a caller-held page.
func TestHelpActionRowHasNoOrdinarySpellingRelationship(t *testing.T) {
	t.Parallel()
	page := cli.HelpPage{
		FlagGroups: []cli.HelpFlagGroup{{
			Title: "Options",
			Flags: []cli.HelpFlag{
				{
					ActionEntry: 7,
					ActionSpelling: cli.FlagSpelling{
						Text: "--help",
					},
					FlagSpellings: []cli.FlagSpellingID{1, 99},
				},
				{
					Flag:          8,
					FlagSpellings: []cli.FlagSpellingID{1},
				},
			},
		}},
		FlagSpellings: map[cli.FlagSpellingID]cli.HelpFlagSpelling{1: {
			ID: 1,
			Spelling: cli.FlagSpelling{
				Text: "--mode",
			},
		}},
	}
	action := clitest.HelpFlagGroup("Options").ActionFlag("--help")
	ordinary := clitest.HelpFlagGroup("Options").Flag("--mode")
	helpPresentationExpectations := []clitest.HelpPresentationExpectation{
		action.Action(),
		action.ActionSpelling(cli.FlagSpelling{
			Text: "--help",
		}),
		action.SpellingCount(0),
		action.SpellingAt(0).DoesNotExist(),
		action.SpellingAt(1).DoesNotExist(),
		ordinary.SpellingCount(1),
		ordinary.SpellingAt(0).Exists(),
		clitest.HelpFlagSpelling("--mode").Exists(),
		clitest.HelpFlagSpelling("--missing").DoesNotExist(),
	}
	clitest.RequireHelpPresentation(t, page, helpPresentationExpectations...)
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

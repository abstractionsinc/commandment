package clitest_test

import (
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

// The page is a public already-observed HelpPage supplied by an external
// consumer. This verifies clitest locator semantics, not how CLI creates Help.
func zeroHelpLocatorPage() cli.HelpPage {
	const (
		spellingID cli.FlagSpellingID     = 1
		entryID    cli.ValueDomainEntryID = 2
	)
	use := cli.HelpValueDomainUse{
		Kind:    cli.ValueDomainUseDestination,
		Entries: []cli.ValueDomainEntryID{entryID},
	}
	page := cli.HelpPage{
		CommandGroups: []cli.HelpCommandGroup{{
			Title: "",
			Commands: []cli.HelpCommand{{
				Name: "",
			}},
		}},
		ArgumentForms: []cli.HelpArgumentForm{
			{
				Terms: []cli.HelpArgumentTerm{{
					ValueDomainUses: []cli.HelpValueDomainUse{use},
				}},
			},
		},
		FlagGroups: []cli.HelpFlagGroup{
			{
				Title: "",
				Flags: []cli.HelpFlag{
					{
						FlagSpellings:   []cli.FlagSpellingID{spellingID},
						ValueDomainUses: []cli.HelpValueDomainUse{use},
					},
				},
			},
		},
		FlagSpellings: map[cli.FlagSpellingID]cli.HelpFlagSpelling{
			spellingID: {
				ID: spellingID,
				Spelling: cli.FlagSpelling{
					Text: "",
				},
			},
		},
		ValueDomainEntries: map[cli.ValueDomainEntryID]cli.HelpValueDomainEntry{
			entryID: {
				ID:   entryID,
				Name: "",
			},
		},
	}
	return page
}

func TestHelpLocatorZeroIndexAndEmptyNameCoordinates(t *testing.T) {
	t.Parallel()
	page := zeroHelpLocatorPage()
	valid := []clitest.HelpPresentationExpectation{
		clitest.HelpCommandGroupAt(0).Exists(),
		clitest.HelpArgumentFormAt(0).Exists(),
		clitest.HelpFlagGroupAt(0).Exists(),
		clitest.HelpCommandGroupAt(0).CommandAt(0).Exists(),
		clitest.HelpArgumentFormAt(0).TermAt(0).Exists(),
		clitest.HelpFlagGroupAt(0).FlagAt(0).Exists(),
		clitest.HelpFlagGroupAt(0).FlagAt(0).SpellingAt(0).Exists(),
		clitest.HelpArgumentFormAt(0).TermAt(0).ValueDomainEntryAt(cli.ValueDomainUseDestination, 0).Exists(),
		clitest.HelpFlagGroupAt(0).FlagAt(0).ValueDomainEntryAt(cli.ValueDomainUseDestination, 0).Exists(),
		clitest.HelpCommandGroup("").Exists(),
		clitest.HelpCommand("").Exists(),
		clitest.HelpFlagGroup("").Exists(),
		clitest.HelpFlagSpelling("").Exists(),
		clitest.HelpValueDomainEntry("").Exists(),
	}
	clitest.RequireHelpPresentation(t, page, valid...)
}

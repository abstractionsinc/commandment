package clitest_test

import (
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestHelpPresentationSpellingAndDomainRelations(t *testing.T) {
	t.Parallel()

	realPage := helpRenderedPage(t)
	helpPresentationExpectations := []clitest.HelpPresentationExpectation{
		clitest.HelpFlagGroup("Scan options").Flag("--mode").Exists(),
		clitest.HelpFlagSpelling("--mode").Exists(),
	}
	clitest.RequireHelpPresentation(t, realPage, helpPresentationExpectations...)

	replacementPage := helpReplacementPage()
	helpPresentationExpectations2 := []clitest.HelpPresentationExpectation{
		clitest.HelpFlagGroup("flags").Flag("--old").Exists(),
		clitest.HelpFlagSpelling("--old").Exists(),
		clitest.HelpFlagSpelling("--old").Replacement().Spelling(cli.FlagSpelling{
			Text: "--new",
		}),
		clitest.HelpFlagSpelling("--new").Replacement().DoesNotExist(),
		clitest.HelpFlagGroup("flags").FlagAt(99).DoesNotExist(),
	}
	clitest.RequireHelpPresentation(t, replacementPage, helpPresentationExpectations2...)

	domainPage := helpDomainPage()
	helpPresentationExpectations3 := []clitest.HelpPresentationExpectation{
		clitest.HelpValueDomainEntry("alias").Exists(),
		clitest.HelpValueDomainEntry("alias").Canonical().Name("canonical"),
		clitest.HelpValueDomainEntry("alias").Replacement().Name("replacement"),
		clitest.HelpValueDomainEntry("plain").Canonical().DoesNotExist(),
		clitest.HelpValueDomainEntry("plain").Replacement().DoesNotExist(),
		clitest.HelpFlagGroup("flags").Flag("--mode").ValueDomainEntryAt(cli.ValueDomainUseDestination, 0).Name("alias"),
	}
	clitest.RequireHelpPresentation(t, domainPage, helpPresentationExpectations3...)
}

func helpDeleteSpellingDetail(t *testing.T, page *cli.HelpPage, text string) {
	t.Helper()
	for id, spelling := range page.FlagSpellings {
		if spelling.Spelling.Text == text {
			delete(page.FlagSpellings, id)
			return
		}
	}
	t.Fatalf("real HelpPage has no spelling detail %q", text)
}

func helpReplacementPage() cli.HelpPage {
	page := cli.HelpPage{
		FlagGroups: []cli.HelpFlagGroup{{
			Title: "flags",
			Flags: []cli.HelpFlag{{
				FlagSpellings: []cli.FlagSpellingID{1, 2},
			}},
		}},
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
	}
	return page
}

func helpDomainPage() cli.HelpPage {
	page := cli.HelpPage{
		FlagGroups: []cli.HelpFlagGroup{{
			Title: "flags",
			Flags: []cli.HelpFlag{{
				FlagSpellings: []cli.FlagSpellingID{10},
				ValueDomainUses: []cli.HelpValueDomainUse{{
					Kind:    cli.ValueDomainUseDestination,
					Entries: []cli.ValueDomainEntryID{1, 2},
				}},
			}},
		}},
		FlagSpellings: map[cli.FlagSpellingID]cli.HelpFlagSpelling{
			10: {
				ID: 10,
				Spelling: cli.FlagSpelling{
					Text: "--mode",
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
			4: {
				ID:   4,
				Name: "plain",
			},
		},
	}
	return page
}

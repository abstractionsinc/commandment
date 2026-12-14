package clitest_test

import (
	"testing"

	"github.com/abstractionsinc/commandment/cli"
	"github.com/abstractionsinc/commandment/clitest"
)

func TestHelpFlagIdentityUsesRelevantSpellingDetails(t *testing.T) {
	t.Parallel()
	page := helpRenderedPage(t)
	group := clitest.HelpFlagGroup("Scan options")
	flag := group.Flag("--mode")
	helpDeleteSpellingDetail(t, &page, "-m")
	helpPresentationExpectations := []clitest.HelpPresentationExpectation{
		flag.Exists(),
		flag.Description("Select the scan mode."),
		flag.SpellingCount(2),
	}
	clitest.RequireHelpPresentation(t, page, helpPresentationExpectations...)
}

func TestHelpFlagIdentityDoesNotRequireReplacementClosure(t *testing.T) {
	t.Parallel()
	page := helpReplacementPage()
	old := page.FlagSpellings[1]
	old.Replacement = 99
	page.FlagSpellings[1] = old
	group := clitest.HelpFlagGroup("flags")
	helpPresentationExpectations := []clitest.HelpPresentationExpectation{
		group.Flag("--old").Exists(),
		group.Flag("--new").Exists(),
		group.Flag("--missing").DoesNotExist(),
		group.Flag("--old").SpellingAt(0).Spelling(old.Spelling),
	}
	clitest.RequireHelpPresentation(t, page, helpPresentationExpectations...)
}

func TestHelpFlagIdentityResolvesDistinctRows(t *testing.T) {
	t.Parallel()
	page := helpReplacementPage()
	group := clitest.HelpFlagGroup("flags")
	page.FlagGroups[0].Flags = append(page.FlagGroups[0].Flags, cli.HelpFlag{
		FlagSpellings: []cli.FlagSpellingID{3},
	})
	page.FlagSpellings[3] = cli.HelpFlagSpelling{
		ID: 3,
		Spelling: cli.FlagSpelling{
			Text: "--other",
		},
	}
	helpPresentationExpectations := []clitest.HelpPresentationExpectation{
		group.Flag("--old").Exists(),
		group.Flag("--other").Exists(),
		group.Flag("--missing").DoesNotExist(),
	}
	clitest.RequireHelpPresentation(t, page, helpPresentationExpectations...)
}

func TestHelpFlagIdentityExcludesOtherGroupsAndActionRows(t *testing.T) {
	t.Parallel()
	page := helpReplacementPage()
	page.FlagGroups = append(page.FlagGroups, cli.HelpFlagGroup{
		Title: "other",
		Flags: []cli.HelpFlag{{
			FlagSpellings: []cli.FlagSpellingID{99},
		}},
	})
	page.FlagGroups[0].Flags = append(page.FlagGroups[0].Flags, cli.HelpFlag{
		ActionEntry: 7,
		ActionSpelling: cli.FlagSpelling{
			Text: "--old",
		},
	})
	group := clitest.HelpFlagGroup("flags")
	clitest.RequireHelpPresentation(t, page, group.Flag("--old").Ordinary(), group.ActionFlag("--old").Action())
}

func TestHelpValueDomainEntryIdentityUsesOrderedRelationship(t *testing.T) {
	t.Parallel()
	page := helpDomainPage()
	delete(page.ValueDomainEntries, 2)
	delete(page.ValueDomainEntries, 3)
	entry := clitest.HelpFlagGroup("flags").Flag("--mode").ValueDomainEntryAt(cli.ValueDomainUseDestination, 0)
	clitest.RequireHelpPresentation(t, page, entry.Exists(), entry.Name("alias"))
}

// A caller-held page can describe direct replacement relationships that the
// CLI declaration compiler would reject. The direct relationship is the proof
// subject here. It does not require a terminating replacement chain.
func TestHelpSpellingDirectReplacementDoesNotRequireAcyclicGraph(t *testing.T) {
	t.Parallel()
	page := helpReplacementPage()
	next := page.FlagSpellings[2]
	next.Replacement = 1
	page.FlagSpellings[2] = next
	old := clitest.HelpFlagSpelling("--old")
	newSpelling := clitest.HelpFlagSpelling("--new")
	helpPresentationExpectations := []clitest.HelpPresentationExpectation{
		old.Exists(),
		newSpelling.Exists(),
		old.Replacement().Spelling(next.Spelling),
		newSpelling.Replacement().Spelling(page.FlagSpellings[1].Spelling),
		clitest.HelpFlagSpelling("--missing").DoesNotExist(),
	}
	clitest.RequireHelpPresentation(t, page, helpPresentationExpectations...)
}
